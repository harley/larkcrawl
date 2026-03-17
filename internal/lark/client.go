package lark

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/harley/larkcrawl/internal/config"
)

type Client struct {
	httpClient *http.Client
	baseURL    string
	appID      string
	appSecret  string
	userIDType string

	mu          sync.Mutex
	token       string
	tokenExpiry time.Time
}

type APIError struct {
	Code int
	Msg  string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("lark api failed: code=%d msg=%s", e.Code, e.Msg)
}

type tokenResponse struct {
	Code              int    `json:"code"`
	Msg               string `json:"msg"`
	TenantAccessToken string `json:"tenant_access_token"`
	Expire            int    `json:"expire"`
}

type envelope[T any] struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data T      `json:"data"`
}

func New(creds config.Credentials) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		baseURL:    creds.BaseURL,
		appID:      creds.AppID,
		appSecret:  creds.AppSecret,
		userIDType: creds.UserIDType,
	}
}

func (c *Client) TenantToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.token != "" && time.Now().Before(c.tokenExpiry) {
		token := c.token
		c.mu.Unlock()
		return token, nil
	}
	c.mu.Unlock()

	payload := map[string]string{
		"app_id":     c.appID,
		"app_secret": c.appSecret,
	}
	var out tokenResponse
	if err := c.do(ctx, http.MethodPost, "/open-apis/auth/v3/tenant_access_token/internal", nil, payload, false, &out); err != nil {
		return "", err
	}
	if out.Code != 0 {
		return "", &APIError{Code: out.Code, Msg: out.Msg}
	}
	c.mu.Lock()
	c.token = out.TenantAccessToken
	c.tokenExpiry = time.Now().Add(time.Duration(out.Expire-60) * time.Second)
	c.mu.Unlock()
	return out.TenantAccessToken, nil
}

func (c *Client) BotInfo(ctx context.Context) (*BotInfo, error) {
	var out envelope[struct {
		Bot BotInfo `json:"bot"`
	}]
	if err := c.do(ctx, http.MethodGet, "/open-apis/bot/v3/info", nil, nil, true, &out); err != nil {
		return nil, err
	}
	if out.Code != 0 {
		return nil, &APIError{Code: out.Code, Msg: out.Msg}
	}
	return &out.Data.Bot, nil
}

func (c *Client) ListChats(ctx context.Context, pageSize int, pageToken string) (ChatListResponse, error) {
	params := url.Values{}
	if pageSize > 0 {
		params.Set("page_size", fmt.Sprintf("%d", pageSize))
	}
	if pageToken != "" {
		params.Set("page_token", pageToken)
	}
	if c.userIDType != "" {
		params.Set("user_id_type", c.userIDType)
	}
	var out envelope[ChatListResponse]
	if err := c.do(ctx, http.MethodGet, "/open-apis/im/v1/chats", params, nil, true, &out); err != nil {
		return ChatListResponse{}, err
	}
	if out.Code != 0 {
		return ChatListResponse{}, &APIError{Code: out.Code, Msg: out.Msg}
	}
	return out.Data, nil
}

func (c *Client) GetChat(ctx context.Context, chatID string) (*Chat, error) {
	var out envelope[struct {
		Chat Chat `json:"chat"`
	}]
	path := "/open-apis/im/v1/chats/" + url.PathEscape(strings.TrimSpace(chatID))
	if err := c.do(ctx, http.MethodGet, path, nil, nil, true, &out); err != nil {
		return nil, err
	}
	if out.Code != 0 {
		return nil, &APIError{Code: out.Code, Msg: out.Msg}
	}
	return &out.Data.Chat, nil
}

func (c *Client) ListChatMembers(ctx context.Context, chatID, pageToken string, pageSize int) (ChatMembersResponse, error) {
	params := url.Values{}
	if pageSize > 0 {
		params.Set("page_size", fmt.Sprintf("%d", pageSize))
	}
	if pageToken != "" {
		params.Set("page_token", pageToken)
	}
	params.Set("member_id_type", c.userIDType)
	path := "/open-apis/im/v1/chats/" + url.PathEscape(strings.TrimSpace(chatID)) + "/members"
	var out envelope[ChatMembersResponse]
	if err := c.do(ctx, http.MethodGet, path, params, nil, true, &out); err != nil {
		return ChatMembersResponse{}, err
	}
	if out.Code != 0 {
		return ChatMembersResponse{}, &APIError{Code: out.Code, Msg: out.Msg}
	}
	return out.Data, nil
}

func (c *Client) ListMessages(ctx context.Context, req MessageListRequest) (MessageListResponse, error) {
	params := url.Values{}
	params.Set("container_id_type", req.ContainerIDType)
	params.Set("container_id", req.ContainerID)
	if req.StartTime != "" {
		params.Set("start_time", req.StartTime)
	}
	if req.EndTime != "" {
		params.Set("end_time", req.EndTime)
	}
	if req.SortType != "" {
		params.Set("sort_type", req.SortType)
	}
	if req.PageSize > 0 {
		params.Set("page_size", fmt.Sprintf("%d", req.PageSize))
	}
	if req.PageToken != "" {
		params.Set("page_token", req.PageToken)
	}
	var out envelope[MessageListResponse]
	if err := c.do(ctx, http.MethodGet, "/open-apis/im/v1/messages", params, nil, true, &out); err != nil {
		return MessageListResponse{}, err
	}
	if out.Code != 0 {
		return MessageListResponse{}, &APIError{Code: out.Code, Msg: out.Msg}
	}
	return out.Data, nil
}

func (c *Client) do(ctx context.Context, method, path string, params url.Values, body any, auth bool, out any) error {
	endpoint := c.baseURL + path
	if len(params) > 0 {
		endpoint += "?" + params.Encode()
	}

	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, payload)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if auth {
		token, err := c.TenantToken(ctx)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("perform request: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("http %d for %s: %s", resp.StatusCode, endpoint, strings.TrimSpace(string(raw)))
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}
