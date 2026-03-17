# OpenClaw Integration

`larkcrawl` works well as a local companion CLI for OpenClaw agents.

## Expected runtime

- Workspace: any local checkout of this repository
- Credentials: repo-local `.env` or shell env for the selected profile, for example `FORGE_LARK_APP_ID` / `FORGE_LARK_APP_SECRET`
- Local archive: `~/.larkcrawl/<profile>.db` for named profiles, or `~/.larkcrawl/larkcrawl.db` for the legacy default profile

Because `cmd/larkcrawl/main.go` loads `.env` automatically, agents can usually run commands directly from the repo root without manually sourcing secrets first.

## Recommended command contract

For agent use, keep to these stable commands:

- `go run ./cmd/larkcrawl --profile onboard doctor`
- `go run ./cmd/larkcrawl --profile onboard sync`
- `go run ./cmd/larkcrawl --profile onboard sync --full`
- `go run ./cmd/larkcrawl --profile onboard search --limit 20 "query terms"`
- `go run ./cmd/larkcrawl --profile onboard search --chat "Onboarding-Admin" --limit 20 "query terms"`
- `go run ./cmd/larkcrawl --profile onboard messages --chat "Onboarding-Admin" --days 7 --limit 50`
- `go run ./cmd/larkcrawl --profile onboard chats list`
- `go run ./cmd/larkcrawl --profile onboard users list`
- `go run ./cmd/larkcrawl --profile onboard status`

## Suggested agent workflow

1. Run `doctor` once per session for the relevant bot/profile if auth might have changed.
2. Run `sync` for that same profile before answering a Lark question.
3. Use `search` for semantic discovery by keyword.
4. Use `messages` for exact slices once the relevant chat or author is known.
5. Fall back to `sql` only when the standard commands are insufficient.

## Prompt pattern

When an OpenClaw agent needs Lark context, use a prompt pattern like:

`Refresh larkcrawl incrementally for profile "onboard", search for "<topic>", then summarize the relevant chats and messages with citations by chat name and timestamp.`

## Notes

- `sync` is incremental by default after the initial archive exists.
- `sync --full` forces a full history pass.
- JSON is the default output contract and should be preferred by agents.
- When multiple profiles exist, agents should always name the target profile instead of assuming a shared archive.
