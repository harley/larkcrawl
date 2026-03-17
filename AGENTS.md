# Agent Instructions

This repository uses `bd` (Beads) for maintainer issue tracking.

## Workflow

Run `bd onboard` to recover local workflow context.

Useful commands:

```bash
bd ready --json
bd show <id>
bd create "Title" -t task -p 2 --json
bd close <id> --reason "Completed" --json
bd dolt push
```

## Shell safety

Always use non-interactive flags for file operations:

```bash
cp -f source dest
mv -f source dest
rm -f file
rm -rf directory
cp -rf source dest
```

## Repo hygiene

- Do not commit secrets, local runtime files, or private handoff notes.
- Keep public docs generic and portable.
- Run `go test ./...` before finishing code changes.
