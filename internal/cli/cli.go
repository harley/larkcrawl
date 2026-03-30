package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/harley/larkcrawl/internal/config"
	"github.com/harley/larkcrawl/internal/lark"
	"github.com/harley/larkcrawl/internal/store"
	"github.com/harley/larkcrawl/internal/syncer"
)

var version = "0.1.0"

const botInfoSource = "GET /open-apis/bot/v3/info"

type cliError struct {
	code int
	err  error
}

func (e *cliError) Error() string {
	return e.err.Error()
}

func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var ce *cliError
	if errors.As(err, &ce) {
		return ce.code
	}
	return 1
}

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	global := flag.NewFlagSet("larkcrawl", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	configPath := global.String("config", "", "")
	profile := global.String("profile", "", "")
	jsonOut := global.Bool("json", true, "")
	plainOut := global.Bool("plain", false, "")
	versionFlag := global.Bool("version", false, "")
	if err := global.Parse(args); err != nil {
		return usageErr(err)
	}
	if *versionFlag {
		_, _ = io.WriteString(stdout, version+"\n")
		return nil
	}
	rest := global.Args()
	if len(rest) == 0 || rest[0] == "help" {
		printUsage(stdout)
		return nil
	}
	r := &runtime{
		ctx:              ctx,
		configPath:       config.ResolvePath(*configPath),
		requestedProfile: strings.TrimSpace(*profile),
		stdout:           stdout,
		stderr:           stderr,
		json:             *jsonOut && !*plainOut,
	}
	return r.dispatch(rest)
}

type runtime struct {
	ctx              context.Context
	configPath       string
	requestedProfile string
	cfg              config.ActiveConfig
	stdout           io.Writer
	stderr           io.Writer
	json             bool
	store            *store.Store
	client           *lark.Client
}

func (r *runtime) dispatch(rest []string) error {
	switch rest[0] {
	case "init":
		return r.runInit(rest[1:])
	case "doctor":
		return r.runDoctor(rest[1:])
	case "sync":
		return r.withServices(true, func() error { return r.runSync(rest[1:]) })
	case "search":
		return r.withServices(false, func() error { return r.runSearch(rest[1:]) })
	case "messages":
		return r.withServices(false, func() error { return r.runMessages(rest[1:]) })
	case "chats":
		return r.withServices(false, func() error { return r.runChats(rest[1:]) })
	case "users":
		return r.withServices(false, func() error { return r.runUsers(rest[1:]) })
	case "sql":
		return r.withServices(false, func() error { return r.runSQL(rest[1:]) })
	case "status":
		return r.withServices(false, func() error { return r.runStatus(rest[1:]) })
	default:
		return usageErr(fmt.Errorf("unknown command %q", rest[0]))
	}
}

func (r *runtime) withServices(withNetwork bool, fn func() error) error {
	cfg, err := config.Load(r.configPath)
	if err != nil {
		return configErr(err)
	}
	active, err := config.ResolveActive(cfg, r.requestedProfile)
	if err != nil {
		return configErr(err)
	}
	r.cfg = active
	dbPath, err := config.ExpandPath(active.DBPath)
	if err != nil {
		return configErr(err)
	}
	r.store, err = store.Open(r.ctx, dbPath)
	if err != nil {
		return dbErr(err)
	}
	defer func() { _ = r.store.Close() }()
	if withNetwork {
		creds, err := config.ResolveCredentials(active)
		if err != nil {
			return authErr(err)
		}
		r.client = lark.New(creds)
	}
	return fn()
}

func (r *runtime) runInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	force := fs.Bool("force", false, "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}

	cfg, path, created, err := config.Ensure(r.configPath)
	if err != nil {
		return configErr(err)
	}
	profileCreated := false
	selectedProfile := r.requestedProfile
	if *force {
		if selectedProfile == "" {
			cfg = config.Default()
		} else {
			config.SetProfile(&cfg, selectedProfile, config.DefaultProfile(selectedProfile))
		}
		profileCreated = selectedProfile != ""
	} else if selectedProfile != "" {
		if _, ok := cfg.Profiles[selectedProfile]; !ok {
			config.SetProfile(&cfg, selectedProfile, config.DefaultProfile(selectedProfile))
			profileCreated = true
		}
	}
	if *force || profileCreated {
		if err := config.Save(path, cfg); err != nil {
			return configErr(err)
		}
	}
	active, err := config.ResolveActive(cfg, selectedProfile)
	if err != nil {
		return configErr(err)
	}

	result := map[string]any{
		"config_path":     path,
		"created":         created,
		"profile":         active.Profile,
		"profile_created": profileCreated,
		"db_path":         active.DBPath,
	}

	if creds, err := config.ResolveCredentials(active); err == nil {
		client := lark.New(creds)
		page, listErr := client.ListChats(r.ctx, 1, "")
		if listErr == nil && len(page.Items) == 1 {
			active.DefaultChatID = page.Items[0].ChatID
			config.SetActive(&cfg, active)
			if err := config.Save(path, cfg); err == nil {
				result["default_chat_id"] = active.DefaultChatID
			}
		} else if listErr != nil {
			result["warning"] = listErr.Error()
		}
	} else {
		result["warning"] = err.Error()
	}
	return r.write(result)
}

func (r *runtime) runDoctor(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	cfg, path, _, err := config.Ensure(r.configPath)
	if err != nil {
		return configErr(err)
	}
	active, err := config.ResolveActive(cfg, r.requestedProfile)
	if err != nil {
		return configErr(err)
	}
	r.cfg = active
	dbPath, err := config.ExpandPath(active.DBPath)
	if err != nil {
		return configErr(err)
	}
	s, err := store.Open(r.ctx, dbPath)
	if err != nil {
		return dbErr(err)
	}
	defer s.Close()
	result := map[string]any{
		"config_path": path,
		"profile":     active.Profile,
		"db_path":     dbPath,
	}

	creds, err := config.ResolveCredentials(active)
	if err != nil {
		result["auth_ok"] = false
		result["auth_error"] = err.Error()
		return r.write(result)
	}
	result["auth_ok"] = true
	result["domain"] = creds.DomainName

	client := lark.New(creds)
	if token, err := client.TenantToken(r.ctx); err != nil {
		result["token_ok"] = false
		result["token_error"] = err.Error()
		return r.write(result)
	} else {
		result["token_ok"] = token != ""
	}
	result["bot_source"] = botInfoSource
	if bot, err := client.BotInfo(r.ctx); err != nil {
		result["bot_ok"] = false
		result["bot_error"] = err.Error()
	} else {
		result["bot"] = bot
		botOK, botWarning := validateBotIdentity(bot)
		result["bot_ok"] = botOK
		if botWarning != "" {
			result["bot_warning"] = botWarning
		}
	}
	if page, err := client.ListChats(r.ctx, 1, ""); err != nil {
		result["chat_access_ok"] = false
		result["chat_access_error"] = err.Error()
	} else {
		result["chat_access_ok"] = true
		result["visible_chat_count_sample"] = len(page.Items)
	}
	status, err := s.Status(r.ctx, active.DefaultChatID)
	if err == nil {
		result["store"] = status
	}
	return r.write(result)
}

func validateBotIdentity(bot *lark.BotInfo) (bool, string) {
	if bot == nil {
		return false, "bot identity response was empty"
	}
	missing := make([]string, 0, 3)
	if strings.TrimSpace(bot.OpenID) == "" {
		missing = append(missing, "open_id")
	}
	if strings.TrimSpace(bot.AppName) == "" {
		missing = append(missing, "app_name")
	}
	if strings.TrimSpace(bot.AvatarURL) == "" {
		missing = append(missing, "avatar_url")
	}
	if len(missing) == 0 {
		return true, ""
	}
	message := "bot identity incomplete: missing " + strings.Join(missing, ", ")
	if strings.TrimSpace(bot.OpenID) == "" {
		return false, message
	}
	return true, message
}

func (r *runtime) runSync(args []string) error {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	full := fs.Bool("full", false, "")
	chat := fs.String("chat", "", "")
	since := fs.String("since", "", "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	var sinceTime *time.Time
	if trimmed := strings.TrimSpace(*since); trimmed != "" {
		parsed, err := time.Parse(time.RFC3339, trimmed)
		if err != nil {
			return usageErr(fmt.Errorf("invalid --since: %w", err))
		}
		sinceTime = &parsed
	}
	targetChat := strings.TrimSpace(*chat)
	if targetChat == "" && strings.TrimSpace(r.cfg.DefaultChatID) != "" {
		targetChat = r.cfg.DefaultChatID
	}
	sync := syncer.New(r.client, r.store, r.cfg.Sync.PageSize, r.cfg.Sync.SyncMembers)
	stats, err := sync.Sync(r.ctx, syncer.Options{
		Full:   *full,
		ChatID: targetChat,
		Since:  sinceTime,
	})
	if err != nil {
		return networkErr(err)
	}
	return r.write(stats)
}

func (r *runtime) runSearch(args []string) error {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	chat := fs.String("chat", "", "")
	author := fs.String("author", "", "")
	limit := fs.Int("limit", 20, "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() == 0 {
		return usageErr(errors.New("search requires a query"))
	}
	rows, err := r.store.Search(r.ctx, store.SearchOptions{
		Query:  strings.Join(fs.Args(), " "),
		Chat:   *chat,
		Author: *author,
		Limit:  *limit,
	})
	if err != nil {
		return dbErr(err)
	}
	return r.write(rows)
}

func (r *runtime) runMessages(args []string) error {
	fs := flag.NewFlagSet("messages", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	chat := fs.String("chat", "", "")
	author := fs.String("author", "", "")
	days := fs.Int("days", 0, "")
	limit := fs.Int("limit", 200, "")
	all := fs.Bool("all", false, "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	var since *time.Time
	if *days > 0 {
		ts := time.Now().UTC().Add(-time.Duration(*days) * 24 * time.Hour)
		since = &ts
	}
	limitValue := *limit
	if *all {
		limitValue = 100000
	}
	rows, err := r.store.Messages(r.ctx, store.MessagesOptions{
		Chat:   *chat,
		Author: *author,
		Since:  since,
		Limit:  limitValue,
	})
	if err != nil {
		return dbErr(err)
	}
	return r.write(rows)
}

func (r *runtime) runChats(args []string) error {
	fs := flag.NewFlagSet("chats", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() == 0 || fs.Arg(0) != "list" {
		return usageErr(errors.New("usage: chats list"))
	}
	rows, err := r.store.Chats(r.ctx)
	if err != nil {
		return dbErr(err)
	}
	return r.write(rows)
}

func (r *runtime) runUsers(args []string) error {
	fs := flag.NewFlagSet("users", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() == 0 || fs.Arg(0) != "list" {
		return usageErr(errors.New("usage: users list"))
	}
	rows, err := r.store.Users(r.ctx)
	if err != nil {
		return dbErr(err)
	}
	return r.write(rows)
}

func (r *runtime) runSQL(args []string) error {
	fs := flag.NewFlagSet("sql", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() == 0 {
		return usageErr(errors.New("sql requires a query"))
	}
	rows, err := r.store.RunReadOnlySQL(r.ctx, strings.Join(fs.Args(), " "))
	if err != nil {
		return dbErr(err)
	}
	return r.write(rows)
}

func (r *runtime) runStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	status, err := r.store.Status(r.ctx, r.cfg.DefaultChatID)
	if err != nil {
		return dbErr(err)
	}
	return r.write(status)
}

func (r *runtime) write(value any) error {
	if r.json {
		encoded, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(r.stdout, string(encoded))
		return err
	}
	_, err := fmt.Fprintf(r.stdout, "%v\n", value)
	return err
}

func printUsage(w io.Writer) {
	_, _ = io.WriteString(w, `larkcrawl

Global options:
  --config PATH
  --profile NAME
  --json
  --plain
  --version

Commands:
  init [--force]
  doctor
  sync [--full] [--chat CHAT_ID] [--since RFC3339]
  search [--chat CHAT] [--author AUTHOR] [--limit N] QUERY
  messages [--chat CHAT] [--author AUTHOR] [--days N] [--limit N] [--all]
  chats list
  users list
  sql QUERY
  status
`)
}

func usageErr(err error) error {
	return &cliError{code: 2, err: err}
}

func configErr(err error) error {
	return &cliError{code: 2, err: err}
}

func authErr(err error) error {
	return &cliError{code: 3, err: err}
}

func dbErr(err error) error {
	return &cliError{code: 4, err: err}
}

func networkErr(err error) error {
	return &cliError{code: 5, err: err}
}
