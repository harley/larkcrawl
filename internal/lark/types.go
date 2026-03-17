package lark

type BotInfo struct {
	OpenID    string `json:"open_id"`
	AppName   string `json:"app_name"`
	AvatarURL string `json:"avatar_url"`
}

type Chat struct {
	ChatID      string   `json:"chat_id"`
	Avatar      string   `json:"avatar"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	OwnerID     string   `json:"owner_id"`
	OwnerIDType string   `json:"owner_id_type"`
	External    bool     `json:"external"`
	TenantKey   string   `json:"tenant_key"`
	Labels      []string `json:"labels"`
	ChatStatus  string   `json:"chat_status"`
}

type ChatListResponse struct {
	Items     []Chat `json:"items"`
	PageToken string `json:"page_token"`
	HasMore   bool   `json:"has_more"`
}

type ChatMember struct {
	MemberIDType string `json:"member_id_type"`
	MemberID     string `json:"member_id"`
	Name         string `json:"name"`
	TenantKey    string `json:"tenant_key"`
}

type ChatMembersResponse struct {
	Items       []ChatMember `json:"items"`
	PageToken   string       `json:"page_token"`
	HasMore     bool         `json:"has_more"`
	MemberTotal int          `json:"member_total"`
}

type Sender struct {
	ID         string `json:"id"`
	IDType     string `json:"id_type"`
	SenderType string `json:"sender_type"`
	TenantKey  string `json:"tenant_key"`
}

type Body struct {
	Content string `json:"content"`
}

type Mention struct {
	Key       string `json:"key"`
	ID        string `json:"id"`
	IDType    string `json:"id_type"`
	Name      string `json:"name"`
	TenantKey string `json:"tenant_key"`
}

type Message struct {
	MessageID      string    `json:"message_id"`
	RootID         string    `json:"root_id"`
	ParentID       string    `json:"parent_id"`
	ThreadID       string    `json:"thread_id"`
	MsgType        string    `json:"msg_type"`
	CreateTime     string    `json:"create_time"`
	UpdateTime     string    `json:"update_time"`
	Deleted        bool      `json:"deleted"`
	Updated        bool      `json:"updated"`
	ChatID         string    `json:"chat_id"`
	Sender         *Sender   `json:"sender"`
	Body           *Body     `json:"body"`
	Mentions       []Mention `json:"mentions"`
	UpperMessageID string    `json:"upper_message_id"`
}

type MessageListRequest struct {
	ContainerIDType string
	ContainerID     string
	StartTime       string
	EndTime         string
	SortType        string
	PageSize        int
	PageToken       string
}

type MessageListResponse struct {
	HasMore   bool      `json:"has_more"`
	PageToken string    `json:"page_token"`
	Items     []Message `json:"items"`
}
