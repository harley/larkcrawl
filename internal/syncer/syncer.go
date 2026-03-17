package syncer

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/harley/larkcrawl/internal/lark"
	"github.com/harley/larkcrawl/internal/store"
)

type Syncer struct {
	client      *lark.Client
	store       *store.Store
	pageSize    int
	syncMembers bool
}

type Options struct {
	Full   bool
	ChatID string
	Since  *time.Time
}

type Stats struct {
	ChatsSynced    int    `json:"chats_synced"`
	MembersSynced  int    `json:"members_synced"`
	MessagesSynced int    `json:"messages_synced"`
	LastChatID     string `json:"last_chat_id,omitempty"`
}

func New(client *lark.Client, s *store.Store, pageSize int, syncMembers bool) *Syncer {
	if pageSize <= 0 {
		pageSize = 50
	}
	return &Syncer{
		client:      client,
		store:       s,
		pageSize:    pageSize,
		syncMembers: syncMembers,
	}
}

func (s *Syncer) DiscoverChats(ctx context.Context) ([]lark.Chat, error) {
	var all []lark.Chat
	pageToken := ""
	for {
		page, err := s.client.ListChats(ctx, s.pageSize, pageToken)
		if err != nil {
			return nil, err
		}
		all = append(all, page.Items...)
		if !page.HasMore || page.PageToken == "" {
			break
		}
		pageToken = page.PageToken
	}
	return all, nil
}

func (s *Syncer) Sync(ctx context.Context, opts Options) (Stats, error) {
	var stats Stats
	var chats []lark.Chat
	if strings.TrimSpace(opts.ChatID) != "" {
		chat, err := s.client.GetChat(ctx, opts.ChatID)
		if err != nil {
			return stats, err
		}
		chats = []lark.Chat{*chat}
	} else {
		var err error
		chats, err = s.DiscoverChats(ctx)
		if err != nil {
			return stats, err
		}
	}
	now := time.Now().UTC()
	for _, chat := range chats {
		stats.LastChatID = chat.ChatID
		stats.ChatsSynced++
		if err := s.store.UpsertChat(ctx, store.ChatRecord{
			ID:          chat.ChatID,
			Name:        fallback(chat.Name, chat.ChatID),
			Description: chat.Description,
			OwnerID:     chat.OwnerID,
			External:    chat.External,
			TenantKey:   chat.TenantKey,
			ChatStatus:  chat.ChatStatus,
			RawJSON:     mustJSON(chat),
			UpdatedAt:   now,
		}); err != nil {
			return stats, err
		}
		if s.syncMembers {
			count, err := s.syncChatMembers(ctx, chat.ChatID, now)
			if err != nil {
				return stats, err
			}
			stats.MembersSynced += count
		}
		count, err := s.syncChatMessages(ctx, chat.ChatID, opts, now)
		if err != nil {
			return stats, err
		}
		stats.MessagesSynced += count
	}
	return stats, nil
}

func (s *Syncer) syncChatMembers(ctx context.Context, chatID string, now time.Time) (int, error) {
	total := 0
	pageToken := ""
	for {
		page, err := s.client.ListChatMembers(ctx, chatID, pageToken, s.pageSize)
		if err != nil {
			return total, err
		}
		for _, member := range page.Items {
			if strings.TrimSpace(member.MemberID) == "" {
				continue
			}
			if err := s.store.UpsertUser(ctx, store.UserRecord{
				ID:        member.MemberID,
				Name:      member.Name,
				TenantKey: member.TenantKey,
				RawJSON:   mustJSON(member),
				UpdatedAt: now,
			}); err != nil {
				return total, err
			}
			if err := s.store.UpsertChatMember(ctx, store.ChatMemberRecord{
				ChatID:    chatID,
				UserID:    member.MemberID,
				Name:      member.Name,
				RawJSON:   mustJSON(member),
				UpdatedAt: now,
			}); err != nil {
				return total, err
			}
			total++
		}
		if !page.HasMore || page.PageToken == "" {
			break
		}
		pageToken = page.PageToken
	}
	return total, nil
}

func (s *Syncer) syncChatMessages(ctx context.Context, chatID string, opts Options, now time.Time) (int, error) {
	state, err := s.store.GetSyncState(ctx, "chat", chatID)
	if err != nil {
		return 0, err
	}
	req := lark.MessageListRequest{
		ContainerIDType: "chat",
		ContainerID:     chatID,
		SortType:        "ByCreateTimeAsc",
		PageSize:        s.pageSize,
	}
	req.EndTime = strconv.FormatInt(now.UTC().Unix(), 10)
	if opts.Full && opts.Since == nil {
		req.SortType = "ByCreateTimeDesc"
	}
	if opts.Since != nil {
		req.StartTime = strconv.FormatInt(opts.Since.UTC().Unix(), 10)
	} else if !opts.Full && state.LastMessageTime != nil {
		nextStart := state.LastMessageTime.UTC().Add(time.Second)
		if nextStart.Before(now.UTC()) {
			req.StartTime = strconv.FormatInt(nextStart.Unix(), 10)
		}
	}
	pageToken := ""
	total := 0
	var latest *time.Time
	for {
		req.PageToken = pageToken
		page, err := s.client.ListMessages(ctx, req)
		if err != nil {
			return total, err
		}
		records := make([]store.MessageRecord, 0, len(page.Items))
		for _, msg := range page.Items {
			createTime, err := parseEpochMillis(msg.CreateTime)
			if err != nil {
				continue
			}
			var updateTime *time.Time
			if trimmed := strings.TrimSpace(msg.UpdateTime); trimmed != "" {
				if parsed, err := parseEpochMillis(trimmed); err == nil {
					updateTime = &parsed
				}
			}
			records = append(records, store.MessageRecord{
				ID:         msg.MessageID,
				ChatID:     fallback(msg.ChatID, chatID),
				SenderID:   senderID(msg.Sender),
				RootID:     msg.RootID,
				ParentID:   msg.ParentID,
				ThreadID:   msg.ThreadID,
				MsgType:    msg.MsgType,
				CreateTime: createTime,
				UpdateTime: updateTime,
				Deleted:    msg.Deleted,
				Content:    normalizeMessageContent(msg),
				BodyJSON:   bodyJSON(msg),
				RawJSON:    mustJSON(msg),
				UpdatedAt:  now,
			})
			if latest == nil || createTime.After(*latest) {
				copyTime := createTime
				latest = &copyTime
			}
		}
		if len(records) > 0 {
			if err := s.store.UpsertMessages(ctx, records); err != nil {
				return total, err
			}
			total += len(records)
		}
		if !page.HasMore || page.PageToken == "" {
			break
		}
		pageToken = page.PageToken
	}
	if latest != nil || total == 0 {
		lastSyncAt := now
		state.LastCursor = pageToken
		state.LastMessageTime = latest
		state.LastSyncAt = &lastSyncAt
		if err := s.store.PutSyncState(ctx, state); err != nil {
			return total, err
		}
	}
	return total, nil
}

func normalizeMessageContent(msg lark.Message) string {
	body := ""
	if msg.Body != nil {
		body = msg.Body.Content
	}
	text := strings.TrimSpace(extractContent(msg.MsgType, body))
	if len(msg.Mentions) > 0 {
		parts := make([]string, 0, len(msg.Mentions))
		for _, mention := range msg.Mentions {
			if mention.Name != "" {
				parts = append(parts, "@"+mention.Name)
			}
		}
		if len(parts) > 0 {
			if text != "" {
				text += "\n"
			}
			text += strings.Join(parts, " ")
		}
	}
	if text == "" {
		text = "[" + fallback(msg.MsgType, "message") + "]"
	}
	return text
}

func extractContent(msgType, body string) string {
	if strings.TrimSpace(body) == "" {
		return ""
	}
	var generic map[string]any
	if err := json.Unmarshal([]byte(body), &generic); err != nil {
		return strings.TrimSpace(body)
	}
	switch msgType {
	case "text":
		if text, _ := generic["text"].(string); text != "" {
			return text
		}
	case "post":
		return extractPostText(generic)
	case "file":
		if name, _ := generic["file_name"].(string); name != "" {
			return "[file] " + name
		}
	case "image":
		return "[image]"
	case "audio":
		return "[audio]"
	case "media":
		if title, _ := generic["file_name"].(string); title != "" {
			return "[media] " + title
		}
		return "[media]"
	}
	for _, key := range []string{"text", "title", "file_name"} {
		if value, _ := generic[key].(string); strings.TrimSpace(value) != "" {
			return value
		}
	}
	raw, _ := json.Marshal(generic)
	return string(raw)
}

func extractPostText(payload map[string]any) string {
	blocks, ok := payload["content"].([]any)
	if !ok {
		if zh, ok := payload["zh_cn"].(map[string]any); ok {
			if nested, ok := zh["content"].([]any); ok {
				blocks = nested
			}
		}
	}
	if len(blocks) == 0 {
		return ""
	}
	var parts []string
	for _, block := range blocks {
		elems, ok := block.([]any)
		if !ok {
			continue
		}
		for _, elem := range elems {
			item, ok := elem.(map[string]any)
			if !ok {
				continue
			}
			if text, _ := item["text"].(string); text != "" {
				parts = append(parts, text)
			}
			if userName, _ := item["user_name"].(string); userName != "" {
				parts = append(parts, "@"+userName)
			}
		}
	}
	return strings.Join(parts, " ")
}

func parseEpochMillis(value string) (time.Time, error) {
	ms, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	return time.UnixMilli(ms).UTC(), nil
}

func bodyJSON(msg lark.Message) string {
	if msg.Body == nil {
		return "{}"
	}
	return fallback(msg.Body.Content, "{}")
}

func senderID(sender *lark.Sender) string {
	if sender == nil {
		return ""
	}
	return sender.ID
}

func mustJSON(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func fallback(value, defaultValue string) string {
	if strings.TrimSpace(value) == "" {
		return defaultValue
	}
	return value
}

func FormatStats(stats Stats) string {
	return fmt.Sprintf("chats=%d members=%d messages=%d", stats.ChatsSynced, stats.MembersSynced, stats.MessagesSynced)
}
