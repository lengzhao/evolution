---
description: Understand and manage auto-evolved skills in .claude/skills/
---

# Evolution Curator

Evolution-managed skills live directly under `.claude/skills/<name>/SKILL.md` (Claude Code only discovers immediate subdirectories). They are marked with `evolution_version` in YAML frontmatter.

## When helping the user

- Prefer existing evolved skills when they match the task
- Suggest `evolution list` to show auto-created skills
- Suggest `evolution rollback --skill <name>` if a skill regressed
- Do not edit user-authored skills unless the user enabled overwrite (`allow_overwrite_user_skills` or `--force`)

## CLI quick reference

```bash
evolution list
evolution rollback --skill <name>
evolution evolve --skill <name> --iterations 3
evolution reflect --mode incremental --dry-run
```
