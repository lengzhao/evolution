---
description: Offline evolve a skill using execution traces
argument-hint: --skill <name> [--iterations 5]
---

Run offline skill evolution for the named skill.

1. Parse `$ARGUMENTS` for `--skill <name>` and optional `--iterations N` (default 5)
2. Ensure project initialized: `evolution init` if `.claude/evolution/` missing
3. Run: `evolution evolve --skill <name> --iterations <N>`
4. Report what changed and remind user they can `evolution rollback --skill <name>`

If traces are insufficient, suggest using the agent more or running with `--dry-run` first.
