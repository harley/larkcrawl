# Contributing

Thanks for your interest in improving `larkcrawl`.

## Before you start

- Open an issue for bugs, feature requests, or major design changes.
- Keep pull requests focused and small when possible.
- Do not commit secrets, local `.env` files, private notes, or generated runtime state.

## Local development

```bash
git clone https://github.com/harley/larkcrawl.git
cd larkcrawl
go test ./...
```

Useful commands:

```bash
go mod verify
go test ./...
go run ./cmd/larkcrawl --help
go build -o ./bin/larkcrawl ./cmd/larkcrawl
```

## Configuration and secrets

- Use environment variables for credentials.
- Start from [.env.example](.env.example) or [config.example.toml](config.example.toml).
- Never paste real secrets into issues, discussions, or pull requests.

## Pull requests

- Add or update tests when behavior changes.
- Update docs if command behavior, config shape, or examples change.
- Keep platform-specific assumptions out of public-facing docs unless clearly labeled.

## Maintainer workflow

Maintainers may mirror work into local issue-tracking tooling, but public contributions should use GitHub Issues and pull requests.
