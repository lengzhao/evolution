# Evolution Plugin

Claude Code plugin that gives agents **Hermes-style self-evolution** for Skills — runtime trace collection, incremental learning, and offline optimization.

## Install (recommended — no compile)

### 1. Add marketplace

In Claude Code:

```text
/plugin marketplace add lengzhao/evolution
```

### 2. Install plugin

```text
/plugin install evolution@lengzhao-evolution
```

Claude Code runs `npm install @lengzhao/claude-code-evolution`, which downloads the pre-built binary for your platform from [GitHub Releases](https://github.com/lengzhao/evolution/releases).

### 3. Initialize project

```bash
evolution init
```

## Alternative: install via npm directly

If you manage plugins manually:

```bash
npm install @lengzhao/claude-code-evolution
# then point Claude Code at the installed plugin directory
```

## Features

- **Runtime learning**: PostToolBatch hook collects traces; every 15 tool calls triggers reflection via `claude -p`
- **Session archive**: SessionEnd hook archives session summary
- **Auto skills**: Writes to `.claude/skills/<name>/` (discoverable by Claude Code) with snapshot rollback
- **Offline evolve**: Multi-iteration skill optimization from trace history

## CLI

```bash
evolution trace ingest --event PostToolBatch
evolution trace stats
evolution reflect --mode incremental [--check-threshold] [--dry-run]
evolution archive
evolution list
evolution rollback --skill <name>
evolution evolve --skill <name> --iterations 5 [--dry-run]
evolution prompt render reflect-incremental --traces-last 15
evolution prompt render reflect-incremental --traces-last 15 --include-raw-traces
evolution init
```

## Development

```bash
make test
make build          # local binary → evolution-plugin/bin/evolution
make release-build  # all platform binaries → dist/
```

See [docs/RELEASING.md](docs/RELEASING.md) for publish workflow.

## Architecture

See [architecture & flow doc](docs/ARCHITECTURE.md) (detailed, implementation-aligned).

Hermes reference analysis: [docs/HERMES-SELF-EVOLUTION.md](docs/HERMES-SELF-EVOLUTION.md).

Design spec: [docs/plans/2026-06-21-evolution-plugin-design.md](docs/plans/2026-06-21-evolution-plugin-design.md).

## License

MIT
