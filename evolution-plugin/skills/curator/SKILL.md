---
description: Understand and manage auto-evolved skills in agent_created/
---

# Evolution Curator

Skills under `.claude/skills/agent_created/` are created automatically by the evolution plugin from session traces.

## When helping the user

- Prefer existing agent_created skills when they match the task
- Suggest `evolution list` to show auto-created skills
- Suggest `evolution rollback --skill <name>` if a skill regressed
- Do not edit user-authored skills in `.claude/skills/` outside `agent_created/` unless asked

## CLI quick reference

```bash
evolution list
evolution rollback --skill <name>
evolution evolve --skill <name> --iterations 3
evolution reflect --mode incremental --dry-run
```
