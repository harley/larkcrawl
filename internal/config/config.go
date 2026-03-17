package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const (
	defaultConfigPath = "~/.larkcrawl/config.toml"
	defaultConfigDir  = "~/.larkcrawl"
	defaultDBPath     = "~/.larkcrawl/larkcrawl.db"
)

type Config struct {
	Version       int                      `toml:"version"`
	DefaultChatID string                   `toml:"default_chat_id"`
	DBPath        string                   `toml:"db_path"`
	Lark          LarkConfig               `toml:"lark"`
	Sync          SyncConfig               `toml:"sync"`
	Profiles      map[string]ProfileConfig `toml:"profiles"`

	hasLegacyProfile bool `toml:"-"`
}

type ProfileConfig struct {
	DefaultChatID string     `toml:"default_chat_id"`
	DBPath        string     `toml:"db_path"`
	Lark          LarkConfig `toml:"lark"`
}

type ActiveConfig struct {
	Profile       string
	Legacy        bool
	DefaultChatID string
	DBPath        string
	Lark          LarkConfig
	Sync          SyncConfig
}

type LarkConfig struct {
	AppIDEnv     string `toml:"app_id_env"`
	AppSecretEnv string `toml:"app_secret_env"`
	Domain       string `toml:"domain"`
	UserIDType   string `toml:"user_id_type"`
}

type SyncConfig struct {
	PageSize    int  `toml:"page_size"`
	FullHistory bool `toml:"full_history"`
	SyncMembers bool `toml:"sync_members"`

	syncMembersSet bool `toml:"-"`
}

type Credentials struct {
	AppID      string
	AppSecret  string
	BaseURL    string
	DomainName string
	UserIDType string
}

func Default() Config {
	return Config{
		Version:          1,
		DBPath:           defaultDBPath,
		Lark:             defaultLarkConfig(""),
		Sync:             defaultSyncConfig(),
		hasLegacyProfile: true,
	}
}

func DefaultProfile(name string) ProfileConfig {
	return ProfileConfig{
		DBPath: defaultDBPathForProfile(name),
		Lark:   defaultLarkConfig(name),
	}
}

func ResolvePath(path string) string {
	if trimmed := strings.TrimSpace(path); trimmed != "" {
		return trimmed
	}
	if envPath := strings.TrimSpace(os.Getenv("LARKCRAWL_CONFIG")); envPath != "" {
		return envPath
	}
	return defaultConfigPath
}

func ExpandPath(path string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", errors.New("path is empty")
	}
	if trimmed == "~" || strings.HasPrefix(trimmed, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home dir: %w", err)
		}
		if trimmed == "~" {
			return home, nil
		}
		return filepath.Join(home, strings.TrimPrefix(trimmed, "~/")), nil
	}
	return trimmed, nil
}

func Load(path string) (Config, error) {
	resolved, err := ExpandPath(ResolvePath(path))
	if err != nil {
		return Config{}, err
	}
	raw, err := os.ReadFile(resolved)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := toml.Unmarshal(raw, &cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	var rawMap map[string]any
	if err := toml.Unmarshal(raw, &rawMap); err != nil {
		return Config{}, fmt.Errorf("decode config map: %w", err)
	}
	cfg.hasLegacyProfile = hasLegacyProfile(rawMap)
	cfg.Sync.syncMembersSet = hasSyncMembers(rawMap)
	return normalize(cfg), nil
}

func Save(path string, cfg Config) error {
	resolved, err := ExpandPath(ResolvePath(path))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
		return fmt.Errorf("mkdir config dir: %w", err)
	}
	encoded, err := toml.Marshal(normalize(cfg))
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	if err := os.WriteFile(resolved, encoded, 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

func Ensure(path string) (Config, string, bool, error) {
	resolved, err := ExpandPath(ResolvePath(path))
	if err != nil {
		return Config{}, "", false, err
	}
	if _, err := os.Stat(resolved); err == nil {
		cfg, loadErr := Load(resolved)
		return cfg, resolved, false, loadErr
	} else if !os.IsNotExist(err) {
		return Config{}, "", false, fmt.Errorf("stat config: %w", err)
	}
	cfg := Default()
	if err := Save(resolved, cfg); err != nil {
		return Config{}, "", false, err
	}
	return cfg, resolved, true, nil
}

func ResolveActive(cfg Config, requested string) (ActiveConfig, error) {
	name := strings.TrimSpace(requested)
	if name != "" {
		if profile, ok := cfg.Profiles[name]; ok {
			return ActiveConfig{
				Profile:       name,
				Legacy:        false,
				DefaultChatID: profile.DefaultChatID,
				DBPath:        profile.DBPath,
				Lark:          profile.Lark,
				Sync:          cfg.Sync,
			}, nil
		}
		if name == "default" && cfg.hasLegacyProfile {
			return ActiveConfig{
				Profile:       "default",
				Legacy:        true,
				DefaultChatID: cfg.DefaultChatID,
				DBPath:        cfg.DBPath,
				Lark:          cfg.Lark,
				Sync:          cfg.Sync,
			}, nil
		}
		return ActiveConfig{}, fmt.Errorf("unknown profile %q (available: %s)", name, strings.Join(AvailableProfiles(cfg), ", "))
	}
	if cfg.hasLegacyProfile || len(cfg.Profiles) == 0 {
		return ActiveConfig{
			Profile:       "default",
			Legacy:        true,
			DefaultChatID: cfg.DefaultChatID,
			DBPath:        cfg.DBPath,
			Lark:          cfg.Lark,
			Sync:          cfg.Sync,
		}, nil
	}
	if len(cfg.Profiles) == 1 {
		names := AvailableProfiles(cfg)
		profile := cfg.Profiles[names[0]]
		return ActiveConfig{
			Profile:       names[0],
			Legacy:        false,
			DefaultChatID: profile.DefaultChatID,
			DBPath:        profile.DBPath,
			Lark:          profile.Lark,
			Sync:          cfg.Sync,
		}, nil
	}
	if profile, ok := cfg.Profiles["default"]; ok {
		return ActiveConfig{
			Profile:       "default",
			Legacy:        false,
			DefaultChatID: profile.DefaultChatID,
			DBPath:        profile.DBPath,
			Lark:          profile.Lark,
			Sync:          cfg.Sync,
		}, nil
	}
	return ActiveConfig{}, fmt.Errorf("config defines multiple profiles; choose one with --profile (%s)", strings.Join(AvailableProfiles(cfg), ", "))
}

func ResolveCredentials(cfg ActiveConfig) (Credentials, error) {
	appIDEnv := fallback(strings.TrimSpace(cfg.Lark.AppIDEnv), "LARK_APP_ID")
	appSecretEnv := fallback(strings.TrimSpace(cfg.Lark.AppSecretEnv), "LARK_APP_SECRET")
	appID := strings.TrimSpace(os.Getenv(appIDEnv))
	appSecret := strings.TrimSpace(os.Getenv(appSecretEnv))
	if appID == "" {
		return Credentials{}, fmt.Errorf("missing app id in %s", appIDEnv)
	}
	if appSecret == "" {
		return Credentials{}, fmt.Errorf("missing app secret in %s", appSecretEnv)
	}
	baseURL, domainName, err := NormalizeDomain(cfg.Lark.Domain)
	if err != nil {
		return Credentials{}, err
	}
	return Credentials{
		AppID:      appID,
		AppSecret:  appSecret,
		BaseURL:    baseURL,
		DomainName: domainName,
		UserIDType: fallback(strings.TrimSpace(cfg.Lark.UserIDType), "open_id"),
	}, nil
}

func AvailableProfiles(cfg Config) []string {
	seen := map[string]struct{}{}
	names := make([]string, 0, len(cfg.Profiles)+1)
	if cfg.hasLegacyProfile || len(cfg.Profiles) == 0 {
		names = append(names, "default")
		seen["default"] = struct{}{}
	}
	for name := range cfg.Profiles {
		if _, ok := seen[name]; ok {
			continue
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func SetLegacyProfile(cfg *Config, profile ProfileConfig) {
	cfg.DefaultChatID = profile.DefaultChatID
	cfg.DBPath = profile.DBPath
	cfg.Lark = profile.Lark
	cfg.hasLegacyProfile = true
}

func SetProfile(cfg *Config, name string, profile ProfileConfig) {
	if strings.TrimSpace(name) == "" {
		SetLegacyProfile(cfg, profile)
		return
	}
	if cfg.Profiles == nil {
		cfg.Profiles = map[string]ProfileConfig{}
	}
	cfg.Profiles[name] = profile
}

func SetActive(cfg *Config, active ActiveConfig) {
	profile := ProfileConfig{
		DefaultChatID: active.DefaultChatID,
		DBPath:        active.DBPath,
		Lark:          active.Lark,
	}
	if active.Legacy {
		SetLegacyProfile(cfg, profile)
		return
	}
	SetProfile(cfg, active.Profile, profile)
}

func NormalizeDomain(domain string) (baseURL string, name string, err error) {
	value := strings.ToLower(strings.TrimSpace(domain))
	switch value {
	case "", "lark":
		return "https://open.larksuite.com", "lark", nil
	case "feishu":
		return "https://open.feishu.cn", "feishu", nil
	default:
		if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
			return strings.TrimRight(domain, "/"), strings.TrimRight(domain, "/"), nil
		}
		return "", "", fmt.Errorf("invalid domain %q", domain)
	}
}

func normalize(cfg Config) Config {
	if cfg.Version == 0 {
		cfg.Version = 1
	}
	cfg.Sync = normalizeSync(cfg.Sync)
	if cfg.hasLegacyProfile || len(cfg.Profiles) == 0 {
		defaults := DefaultProfile("")
		if strings.TrimSpace(cfg.DBPath) == "" {
			cfg.DBPath = defaults.DBPath
		}
		cfg.Lark = normalizeLark(cfg.Lark, "")
		cfg.hasLegacyProfile = true
	}
	if len(cfg.Profiles) > 0 {
		normalized := make(map[string]ProfileConfig, len(cfg.Profiles))
		for name, profile := range cfg.Profiles {
			normalized[name] = normalizeProfile(profile, name)
		}
		cfg.Profiles = normalized
	}
	return cfg
}

func normalizeProfile(profile ProfileConfig, name string) ProfileConfig {
	defaults := DefaultProfile(name)
	if strings.TrimSpace(profile.DBPath) == "" {
		profile.DBPath = defaults.DBPath
	}
	profile.Lark = normalizeLark(profile.Lark, name)
	return profile
}

func normalizeLark(cfg LarkConfig, profileName string) LarkConfig {
	defaults := defaultLarkConfig(profileName)
	if strings.TrimSpace(cfg.AppIDEnv) == "" {
		cfg.AppIDEnv = defaults.AppIDEnv
	}
	if strings.TrimSpace(cfg.AppSecretEnv) == "" {
		cfg.AppSecretEnv = defaults.AppSecretEnv
	}
	if strings.TrimSpace(cfg.Domain) == "" {
		cfg.Domain = defaults.Domain
	}
	if strings.TrimSpace(cfg.UserIDType) == "" {
		cfg.UserIDType = defaults.UserIDType
	}
	return cfg
}

func normalizeSync(cfg SyncConfig) SyncConfig {
	defaults := defaultSyncConfig()
	if cfg.PageSize <= 0 || cfg.PageSize > 200 {
		cfg.PageSize = defaults.PageSize
	}
	if !cfg.syncMembersSet && !cfg.SyncMembers {
		cfg.SyncMembers = defaults.SyncMembers
	}
	return cfg
}

func defaultSyncConfig() SyncConfig {
	return SyncConfig{
		PageSize:    50,
		FullHistory: false,
		SyncMembers: true,
	}
}

func defaultLarkConfig(profileName string) LarkConfig {
	appIDEnv := "LARK_APP_ID"
	appSecretEnv := "LARK_APP_SECRET"
	if prefix := profileEnvPrefix(profileName); prefix != "" {
		appIDEnv = prefix + "_LARK_APP_ID"
		appSecretEnv = prefix + "_LARK_APP_SECRET"
	}
	return LarkConfig{
		AppIDEnv:     appIDEnv,
		AppSecretEnv: appSecretEnv,
		Domain:       fallback(strings.TrimSpace(os.Getenv("LARK_DOMAIN")), "lark"),
		UserIDType:   fallback(strings.TrimSpace(os.Getenv("LARK_USER_ID_TYPE")), "open_id"),
	}
}

func defaultDBPathForProfile(name string) string {
	if slug := profileDBSlug(name); slug != "" {
		return filepath.Join(defaultConfigDir, slug+".db")
	}
	return defaultDBPath
}

func profileEnvPrefix(name string) string {
	sanitized := sanitizeProfileName(name)
	if sanitized == "" || sanitized == "DEFAULT" {
		return ""
	}
	return sanitized
}

func profileDBSlug(name string) string {
	sanitized := strings.ToLower(sanitizeProfileName(name))
	if sanitized == "" || sanitized == "default" {
		return ""
	}
	return sanitized
}

func sanitizeProfileName(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	lastUnderscore := false
	for _, r := range trimmed {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r - ('a' - 'A'))
			lastUnderscore = false
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastUnderscore = false
		default:
			if !lastUnderscore {
				b.WriteByte('_')
				lastUnderscore = true
			}
		}
	}
	return strings.Trim(b.String(), "_")
}

func hasLegacyProfile(raw map[string]any) bool {
	_, hasDefaultChat := raw["default_chat_id"]
	_, hasDBPath := raw["db_path"]
	_, hasLark := raw["lark"]
	return hasDefaultChat || hasDBPath || hasLark
}

func hasSyncMembers(raw map[string]any) bool {
	syncRaw, ok := raw["sync"].(map[string]any)
	if !ok {
		return false
	}
	_, ok = syncRaw["sync_members"]
	return ok
}

func fallback(value, defaultValue string) string {
	if strings.TrimSpace(value) == "" {
		return defaultValue
	}
	return value
}
