# Evolution Plugin

Claude Code plugin that gives agents **Hermes-style self-evolution** for Skills — runtime trace collection, incremental learning, and offline optimization.

## Features

- **Runtime learning**: PostToolBatch hook collects traces; every 15 tool calls triggers reflection via `claude -p`
- **Session archive**: SessionEnd hook archives session summary
- **Auto skills**: Writes to `.claude/skills/agent_created/` with snapshot rollback
- **Offline evolve**: Multi-iteration skill optimization from trace history

## Install

```bash
# Build binary
make build

# Load plugin locally
claude --plugin-dir ./evolution-plugin
```

Initialize in your project:

```bash
evolution init
```

## CLI

```bash
evolution trace ingest --event PostToolBatch --stdin
evolution trace stats
evolution reflect --mode incremental [--check-threshold] [--dry-run]
evolution archive
evolution list
evolution rollback --skill <name>
evolution evolve --skill <name> --iterations 5 [--dry-run]
evolution prompt render reflect-incremental --traces-last 15
evolution init
```

## Architecture

See [design doc](docs/plans/2026-06-21-evolution-plugin-design.md).

## Development

```bash
make test
make build
```

## License

MIT
