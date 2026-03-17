package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHelpOutput(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if err := Run(context.Background(), []string{"help"}, &stdout, &stderr); err != nil {
		t.Fatalf("Run(help) error: %v", err)
	}
	if !strings.Contains(stdout.String(), "sync") {
		t.Fatalf("help output missing sync command: %q", stdout.String())
	}
}

func TestStatusUsesSelectedProfileDB(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	raw := `
version = 1

[sync]
page_size = 50
sync_members = true

[profiles.forge]
db_path = "` + filepath.Join(dir, "forge.db") + `"
default_chat_id = "oc_123"

[profiles.forge.lark]
app_id_env = "FORGE_LARK_APP_ID"
app_secret_env = "FORGE_LARK_APP_SECRET"
`
	if err := os.WriteFile(configPath, []byte(raw), 0o600); err != nil {
		t.Fatalf("WriteFile error: %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	err := Run(context.Background(), []string{"--config", configPath, "--profile", "forge", "status"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("Run(status) error: %v", err)
	}
	if !strings.Contains(stdout.String(), `"db_path": "`+filepath.Join(dir, "forge.db")+`"`) {
		t.Fatalf("status output missing forge db path: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), `"default_chat_id": "oc_123"`) {
		t.Fatalf("status output missing forge default chat: %q", stdout.String())
	}
}
