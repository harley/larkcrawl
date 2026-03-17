# Profiles

`larkcrawl` can use one legacy default profile or multiple named profiles. Each profile should point at its own credentials and its own SQLite archive.

## Why profiles exist

- Different Lark bots can see different chats.
- Search results should stay inside the visibility boundary of one bot/account.
- Operators should switch profiles explicitly instead of rewriting `.env` files.

## Recommended config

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

If you keep using a single bot/account, the legacy top-level config still works and continues to default to:

```toml
db_path = "~/.larkcrawl/larkcrawl.db"

[lark]
app_id_env = "LARK_APP_ID"
app_secret_env = "LARK_APP_SECRET"
domain = "lark"
```

## Command examples

```bash
larkcrawl --profile forge doctor
larkcrawl --profile forge sync
larkcrawl --profile onboard search --chat "Onboarding-Admin" "laptop setup"
larkcrawl --profile onboard messages --chat "Onboarding-Admin" --limit 30
```

## Defaults for named profiles

When `init --profile <name>` creates a new profile scaffold, it defaults to:

- `db_path = "~/.larkcrawl/<name>.db"`
- `app_id_env = "<NAME>_LARK_APP_ID"`
- `app_secret_env = "<NAME>_LARK_APP_SECRET"`

Profile names are normalized for env vars and DB filenames, so `onboard-agent` becomes `ONBOARD_AGENT_LARK_APP_ID` and `~/.larkcrawl/onboard_agent.db`.
