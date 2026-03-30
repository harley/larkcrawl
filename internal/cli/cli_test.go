package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func TestDoctorFlagsEmptyBotIdentity(t *testing.T) {
	server := newFakeLarkServer(t, `{"open_id":"","app_name":"","avatar_url":""}`)
	configPath := writeDoctorConfig(t, t.TempDir(), server.URL)
	t.Setenv("LARK_APP_ID", "cli_test")
	t.Setenv("LARK_APP_SECRET", "secret_test")

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if err := Run(context.Background(), []string{"--config", configPath, "doctor"}, &stdout, &stderr); err != nil {
		t.Fatalf("Run(doctor) error: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("Unmarshal doctor output: %v\noutput=%s", err, stdout.String())
	}
	if got["auth_ok"] != true || got["token_ok"] != true || got["chat_access_ok"] != true {
		t.Fatalf("doctor health unexpectedly failed: %v", got)
	}
	if got["bot_ok"] != false {
		t.Fatalf("bot_ok = %v, want false when identity is empty", got["bot_ok"])
	}
	if got["bot_source"] != botInfoSource {
		t.Fatalf("bot_source = %v, want %q", got["bot_source"], botInfoSource)
	}
	if warning, _ := got["bot_warning"].(string); !strings.Contains(warning, "open_id") {
		t.Fatalf("bot_warning = %q, want missing open_id guidance", warning)
	}
}

func TestDoctorWarnsOnPartialBotIdentity(t *testing.T) {
	server := newFakeLarkServer(t, `{"open_id":"ou_test","app_name":"","avatar_url":""}`)
	configPath := writeDoctorConfig(t, t.TempDir(), server.URL)
	t.Setenv("LARK_APP_ID", "cli_test")
	t.Setenv("LARK_APP_SECRET", "secret_test")

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if err := Run(context.Background(), []string{"--config", configPath, "doctor"}, &stdout, &stderr); err != nil {
		t.Fatalf("Run(doctor) error: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("Unmarshal doctor output: %v\noutput=%s", err, stdout.String())
	}
	if got["bot_ok"] != true {
		t.Fatalf("bot_ok = %v, want true when open_id is present", got["bot_ok"])
	}
	if warning, _ := got["bot_warning"].(string); !strings.Contains(warning, "app_name") || !strings.Contains(warning, "avatar_url") {
		t.Fatalf("bot_warning = %q, want missing field guidance", warning)
	}
}

func newFakeLarkServer(t *testing.T, botJSON string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/open-apis/auth/v3/tenant_access_token/internal", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","tenant_access_token":"tok","expire":7200}`))
	})
	mux.HandleFunc("/open-apis/bot/v3/info", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"bot":` + botJSON + `}}`))
	})
	mux.HandleFunc("/open-apis/im/v1/chats", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"items":[],"page_token":"","has_more":false}}`))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func writeDoctorConfig(t *testing.T, dir, baseURL string) string {
	t.Helper()
	configPath := filepath.Join(dir, "config.toml")
	raw := `
version = 1
db_path = "` + filepath.Join(dir, "doctor.db") + `"

[lark]
app_id_env = "LARK_APP_ID"
app_secret_env = "LARK_APP_SECRET"
domain = "` + baseURL + `"
`
	if err := os.WriteFile(configPath, []byte(raw), 0o600); err != nil {
		t.Fatalf("WriteFile error: %v", err)
	}
	return configPath
}
