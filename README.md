# larkcrawl

`larkcrawl` is a local-first CLI for mirroring Lark chat metadata and message history into SQLite for offline search, inspection, and automation.

It is inspired by [`discrawl`](https://github.com/steipete/discrawl): keep data local, keep the query surface simple, and let agents or operators read from a deterministic archive instead of depending on live chat search.

## Features

- local SQLite archive with WAL and FTS5
- incremental and full-history sync
- offline search and message inspection
- cached chat and user directory views
- read-only SQL for ad hoc queries
- JSON-first CLI output for automation
- profile-aware config for multiple Lark bot accounts

## Requirements

- Go `1.25.8+`
- a Lark or Feishu app with read access to the chats you want to archive
- the required IM/chat scopes granted in the Lark developer console

At minimum, verify your app has appropriate chat read permissions such as:

- `im:chat:readonly`
- `im:chat`
- `im:chat.group_info:readonly`
- `im:chat:read`

If `doctor` or `sync` fails with `Access denied`, check scopes and group-history permissions first.

## Install

### Build from source

```bash
git clone https://github.com/harley/larkcrawl.git
cd larkcrawl
go build -o ./bin/larkcrawl ./cmd/larkcrawl
./bin/larkcrawl --version
```

### Run without building

```bash
go run ./cmd/larkcrawl --help
```

### Install with `go install`

```bash
go install github.com/harley/larkcrawl/cmd/larkcrawl@latest
```

## Quick Start

Single-profile setup:

```bash
export LARK_APP_ID="cli_xxx"
export LARK_APP_SECRET="secret_xxx"

larkcrawl init
larkcrawl doctor
larkcrawl sync --full
larkcrawl search "onboarding"
```

Multi-profile setup:

```bash
export FORGE_LARK_APP_ID="cli_xxx"
export FORGE_LARK_APP_SECRET="secret_xxx"
export ONBOARD_LARK_APP_ID="cli_yyy"
export ONBOARD_LARK_APP_SECRET="secret_yyy"

larkcrawl --profile forge init
larkcrawl --profile forge doctor
larkcrawl --profile forge sync
larkcrawl --profile onboard search "laptop setup"
```

## Commands

- `init` creates or updates the local config
- `doctor` checks config, auth, bot identity, DB access, and FTS wiring
- `sync` refreshes local chat history incrementally or with `--full`
- `search` runs FTS queries over archived content
- `messages` lists exact stored message slices
- `chats list` lists cached chat metadata
- `users list` lists cached users
- `sql` runs read-only `SELECT` and `EXPLAIN` queries against the local archive
- `status` summarizes counts and sync state

Run `larkcrawl help` for the current command surface.

## Configuration

Default paths:

- config: `~/.larkcrawl/config.toml`
- database: `~/.larkcrawl/larkcrawl.db`

For a single bot/account, legacy top-level config continues to work:

```toml
version = 1
db_path = "~/.larkcrawl/larkcrawl.db"

[lark]
app_id_env = "LARK_APP_ID"
app_secret_env = "LARK_APP_SECRET"
domain = "lark"
user_id_type = "open_id"

[sync]
page_size = 50
sync_members = true
```

For multiple bots/accounts, use named profiles:

```toml
version = 1

[sync]
page_size = 50
sync_members = true

[profiles.forge]
db_path = "~/.larkcrawl/forge.db"

[profiles.forge.lark]
app_id_env = "FORGE_LARK_APP_ID"
app_secret_env = "FORGE_LARK_APP_SECRET"
domain = "lark"

[profiles.onboard]
db_path = "~/.larkcrawl/onboard.db"

[profiles.onboard.lark]
app_id_env = "ONBOARD_LARK_APP_ID"
app_secret_env = "ONBOARD_LARK_APP_SECRET"
domain = "lark"
```

When multiple profiles are configured, pass `--profile <name>` explicitly.

See:

- [config.example.toml](config.example.toml)
- [docs/PROFILES.md](docs/PROFILES.md)

## Documentation

- [docs/PROFILES.md](docs/PROFILES.md): multi-profile setup and defaults
- [docs/OPENCLAW.md](docs/OPENCLAW.md): OpenClaw integration notes
- [docs/AUTOMATION.md](docs/AUTOMATION.md): bootstrap and VPS automation usage
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): internal architecture overview

## Development

```bash
go test ./...
```

Public bug reports and feature requests are welcome through GitHub Issues. Maintainers may mirror internal work into local tooling as needed.

## License

[MIT](LICENSE)
