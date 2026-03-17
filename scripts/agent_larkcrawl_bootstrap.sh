#!/usr/bin/env bash
set -euo pipefail

REPO="${REPO:-https://github.com/harley/larkcrawl.git}"
WORKDIR="${WORKDIR:-$HOME/code/larkcrawl}"
ENV_SOURCE="${ENV_SOURCE:-}"
RUN_FULL_SYNC="${RUN_FULL_SYNC:-0}"
PROFILE="${PROFILE:-}"

log() {
  printf '[agent-larkcrawl] %s\n' "$*"
}

require_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    log "missing required command: $1"
    exit 2
  fi
}

copy_env_if_needed() {
  if [[ -f "$WORKDIR/.env" ]]; then
    log "using existing $WORKDIR/.env"
    return 0
  fi
  if [[ -n "$ENV_SOURCE" ]]; then
    if [[ ! -f "$ENV_SOURCE" ]]; then
      log "ENV_SOURCE does not exist: $ENV_SOURCE"
      exit 2
    fi
    cp -f "$ENV_SOURCE" "$WORKDIR/.env"
    chmod 600 "$WORKDIR/.env"
    log "copied env file into $WORKDIR/.env"
    return 0
  fi
  log "no .env found and ENV_SOURCE not provided"
  log "create $WORKDIR/.env with the Lark app credentials for your selected profile, or rerun with ENV_SOURCE=/path/to/.env"
  exit 2
}

cli_args() {
  if [[ -n "$PROFILE" ]]; then
    printf -- '--profile\n%s\n' "$PROFILE"
  fi
}

clone_or_update_repo() {
  mkdir -p "$(dirname "$WORKDIR")"
  if [[ -d "$WORKDIR/.git" ]]; then
    log "updating existing repo in $WORKDIR"
    git -C "$WORKDIR" pull --ff-only
  else
    log "cloning $REPO into $WORKDIR"
    git clone "$REPO" "$WORKDIR"
  fi
}

main() {
  require_cmd git
  require_cmd go

  clone_or_update_repo
  copy_env_if_needed

  cd "$WORKDIR"

  log "downloading go modules"
  go mod download

  log "running tests"
  go test ./...

  log "building larkcrawl"
  go build -o ./bin/larkcrawl ./cmd/larkcrawl

  mapfile -t profile_args < <(cli_args)
  if [[ -n "$PROFILE" ]]; then
    log "using profile: $PROFILE"
  fi

  log "running doctor"
  ./bin/larkcrawl "${profile_args[@]}" doctor

  if [[ "$RUN_FULL_SYNC" == "1" ]]; then
    log "running full sync"
    ./bin/larkcrawl "${profile_args[@]}" sync --full
  else
    log "running incremental sync"
    ./bin/larkcrawl "${profile_args[@]}" sync
  fi

  log "showing status"
  ./bin/larkcrawl "${profile_args[@]}" status

  log "ready"
  log "example search: $WORKDIR/bin/larkcrawl ${PROFILE:+--profile $PROFILE }search --limit 10 \"onboarding\""
}

main "$@"
