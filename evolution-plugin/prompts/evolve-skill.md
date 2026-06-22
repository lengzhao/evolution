You are evolving an existing Claude Code skill using execution traces.

## Skill: {{.SkillName}}
## Iteration: {{.Iteration}}

## Current SKILL.md
{{.Content}}

{{if .TasksJSON}}
## Task context from traces (grouped)
{{.TasksJSON}}
{{end}}

## Related traces (JSON, raw)
{{.TracesJSON}}

## Instructions
Improve the skill based on what worked and what failed in traces.
Keep the same purpose. Stay under 15KB. Include YAML frontmatter.

Respond with JSON: `{"content":"<full improved SKILL.md>"}`

Output ONLY valid JSON.
