package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeDomain(t *testing.T) {
	tests := []struct {
		input   string
		baseURL string
		name    string
		wantErr bool
	}{
		{input: "", baseURL: "https://open.larksuite.com", name: "lark"},
		{input: "lark", baseURL: "https://open.larksuite.com", name: "lark"},
		{input: "feishu", baseURL: "https://open.feishu.cn", name: "feishu"},
		{input: "https://custom.example.com", baseURL: "https://custom.example.com", name: "https://custom.example.com"},
		{input: "bad-domain", wantErr: true},
	}

	for _, tt := range tests {
		baseURL, name, err := NormalizeDomain(tt.input)
		if tt.wantErr {
			if err == nil {
				t.Fatalf("NormalizeDomain(%q) expected error", tt.input)
			}
			continue
		}
		if err != nil {
			t.Fatalf("NormalizeDomain(%q) unexpected error: %v", tt.input, err)
		}
		if baseURL != tt.baseURL || name != tt.name {
			t.Fatalf("NormalizeDomain(%q) = (%q, %q), want (%q, %q)", tt.input, baseURL, name, tt.baseURL, tt.name)
		}
	}
}

func TestResolveActiveLegacyDefault(t *testing.T) {
	cfg := Default()

	active, err := ResolveActive(cfg, "")
	if err != nil {
		t.Fatalf("ResolveActive legacy error: %v", err)
	}
	if active.Profile != "default" || !active.Legacy {
		t.Fatalf("ResolveActive legacy = %#v, want default legacy profile", active)
	}
	if active.DBPath != defaultDBPath {
		t.Fatalf("ResolveActive legacy db path = %q, want %q", active.DBPath, defaultDBPath)
	}
	if active.Lark.AppIDEnv != "LARK_APP_ID" || active.Lark.AppSecretEnv != "LARK_APP_SECRET" {
		t.Fatalf("ResolveActive legacy envs = (%q, %q)", active.Lark.AppIDEnv, active.Lark.AppSecretEnv)
	}
}

func TestResolveActiveNamedProfileUsesProfileDefaults(t *testing.T) {
	cfg := normalize(Config{
		Profiles: map[string]ProfileConfig{
			"forge": {},
		},
	})

	active, err := ResolveActive(cfg, "forge")
	if err != nil {
		t.Fatalf("ResolveActive forge error: %v", err)
	}
	if active.Legacy {
		t.Fatalf("ResolveActive forge unexpectedly resolved legacy profile")
	}
	if active.DBPath != filepath.Join(defaultConfigDir, "forge.db") {
		t.Fatalf("ResolveActive forge db path = %q", active.DBPath)
	}
	if active.Lark.AppIDEnv != "FORGE_LARK_APP_ID" || active.Lark.AppSecretEnv != "FORGE_LARK_APP_SECRET" {
		t.Fatalf("ResolveActive forge envs = (%q, %q)", active.Lark.AppIDEnv, active.Lark.AppSecretEnv)
	}
}

func TestResolveActiveSoleProfileWithoutSelection(t *testing.T) {
	cfg := normalize(Config{
		Profiles: map[string]ProfileConfig{
			"onboard-agent": {},
		},
	})

	active, err := ResolveActive(cfg, "")
	if err != nil {
		t.Fatalf("ResolveActive sole profile error: %v", err)
	}
	if active.Profile != "onboard-agent" || active.Legacy {
		t.Fatalf("ResolveActive sole profile = %#v", active)
	}
	if active.Lark.AppIDEnv != "ONBOARD_AGENT_LARK_APP_ID" {
		t.Fatalf("ResolveActive sole profile app env = %q", active.Lark.AppIDEnv)
	}
}

func TestResolveActiveRequiresSelectionForMultipleProfiles(t *testing.T) {
	cfg := normalize(Config{
		Profiles: map[string]ProfileConfig{
			"forge":   {},
			"onboard": {},
		},
	})

	_, err := ResolveActive(cfg, "")
	if err == nil {
		t.Fatalf("ResolveActive expected error for multiple profiles without selection")
	}
	if !strings.Contains(err.Error(), "--profile") {
		t.Fatalf("ResolveActive error = %q, want --profile guidance", err.Error())
	}
}

func TestLoadProfileOnlyConfigDoesNotInventLegacyProfile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	raw := `
version = 1

[sync]
page_size = 50
sync_members = true

[profiles.forge]
db_path = "~/.larkcrawl/forge.db"

[profiles.forge.lark]
app_id_env = "FORGE_LARK_APP_ID"
app_secret_env = "FORGE_LARK_APP_SECRET"
`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatalf("WriteFile error: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if names := AvailableProfiles(cfg); len(names) != 1 || names[0] != "forge" {
		t.Fatalf("AvailableProfiles = %v, want [forge]", names)
	}
}

func TestLoadAllowsSyncMembersFalse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	raw := `
version = 1

[sync]
page_size = 50
sync_members = false
`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatalf("WriteFile error: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if cfg.Sync.SyncMembers {
		t.Fatalf("Load preserved sync_members=false incorrectly: %#v", cfg.Sync)
	}
}
