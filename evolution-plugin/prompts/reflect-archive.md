You are archiving a Claude Code session for future skill evolution.

## Recent traces (JSON)
{{.TracesJSON}}

## Instructions
Summarize what was accomplished, what failed, and what might become a skill later.
Respond with JSON: `{"action":"skip"}` unless there is a clear reusable workflow worth a new skill now.

If creating a skill, use:
`{"action":"create","skill_name":"<kebab-name>","content":"<full SKILL.md>"}`

Output ONLY valid JSON.
