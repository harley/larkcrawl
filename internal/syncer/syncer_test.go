package syncer

import (
	"testing"

	"github.com/harley/larkcrawl/internal/lark"
)

func TestNormalizeMessageContentText(t *testing.T) {
	msg := lark.Message{
		MsgType: "text",
		Body:    &lark.Body{Content: `{"text":"hello world"}`},
	}
	if got := normalizeMessageContent(msg); got != "hello world" {
		t.Fatalf("normalizeMessageContent(text) = %q", got)
	}
}

func TestNormalizeMessageContentPostWithMentions(t *testing.T) {
	msg := lark.Message{
		MsgType: "post",
		Body:    &lark.Body{Content: `{"zh_cn":{"content":[[{"tag":"text","text":"ship"},{"tag":"at","user_name":"harley"}]]}}`},
		Mentions: []lark.Mention{
			{Name: "harley"},
		},
	}
	if got := normalizeMessageContent(msg); got != "ship @harley\n@harley" {
		t.Fatalf("normalizeMessageContent(post) = %q", got)
	}
}
