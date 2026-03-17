# Automation and VPS Setup

Use this guide when you want to run `larkcrawl` non-interactively on a VPS, workstation, or agent host.

## Goal

Set up `larkcrawl`, keep its local Lark archive fresh, and use it as a read-only source before answering questions that depend on Lark messages.

## Assumptions

- `git` and `go` are available
- a `.env` file or shell environment provides the credentials for the profile you plan to use
- the host can write to `~/.larkcrawl/`

## Fastest path

Run the bootstrap script:

```bash
curl -fsSL https://raw.githubusercontent.com/harley/larkcrawl/main/scripts/agent_larkcrawl_bootstrap.sh -o /tmp/agent_larkcrawl_bootstrap.sh
chmod +x /tmp/agent_larkcrawl_bootstrap.sh
PROFILE=onboard ENV_SOURCE=/path/to/lark.env /tmp/agent_larkcrawl_bootstrap.sh
```

If the repo is already cloned and `.env` already exists in the repo, run:

```bash
PROFILE=onboard /path/to/larkcrawl/scripts/agent_larkcrawl_bootstrap.sh
```

## What the script does

1. Clone or update the repo
2. Ensure `.env` exists in the checkout
3. Run `go mod download`
4. Run `go test ./...`
5. Build `bin/larkcrawl`
6. Run `bin/larkcrawl doctor`
7. Run `bin/larkcrawl --profile <name> sync` by default, or `sync --full` if `RUN_FULL_SYNC=1`
8. Run `bin/larkcrawl --profile <name> status`

## Stable commands after setup

```bash
./bin/larkcrawl --profile onboard doctor
./bin/larkcrawl --profile onboard sync
./bin/larkcrawl --profile onboard search --limit 10 "query"
./bin/larkcrawl --profile onboard messages --chat "Chat Name" --days 7 --limit 50
./bin/larkcrawl --profile onboard chats list
./bin/larkcrawl --profile onboard users list
./bin/larkcrawl --profile onboard status
```

## Operational guidance

- keep one archive DB per bot/profile
- run `doctor` after credential or scope changes
- use incremental `sync` before answering Lark-related questions
- use `sync --full` deliberately for first-time backfills or repairs
- do not mutate the SQLite database manually when a sync fails
