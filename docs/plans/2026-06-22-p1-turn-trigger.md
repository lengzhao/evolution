# P1：Turn 触发 Reflect + Skill 摘要 + UserPromptExpansion

> **Date:** 2026-06-22 · **Status:** Implemented

## 目标

1. **按 turn 触发 reflect** — 不再在 PostToolBatch 按全局 tool count 触发（默认）
2. **Reflect 输入带 skill description 摘要** — `SkillsJSON` 替代纯 skill 名列表
3. **UserPromptExpansion hook** — 采集 slash command / MCP prompt 展开文本

## 触发逻辑

```mermaid
sequenceDiagram
    participant U as User
    participant UPS as UserPromptSubmit/Expansion
    participant PTB as PostToolBatch
    participant DB as SQLite
    participant R as reflect (background)

    U->>UPS: 新 prompt（turn N 结束）
    UPS->>DB: RecordUserPrompt → turn N+1
    UPS->>UPS: ShouldReflectTurn(turn N)?
    alt 满足 min_tools_per_turn
        UPS->>R: detachReflect --turn-index N
        R->>DB: TracesForTurn(N) → MarkReflectTurn(N)
    end
    U->>PTB: tool calls（归属 turn N+1）
    PTB->>DB: IngestTrace
```

- **SessionEnd：** 对最后一个未 reflect 的 turn 补触发 incremental；archive reflect 仍独立
- **Legacy：** `reflect_trigger_mode: tool_count` 保留 PostToolBatch 旧行为

## 配置

| 键 | 默认 | 说明 |
|----|------|------|
| `reflect_trigger_mode` | `turn` | `turn` 或 `tool_count` |
| `min_tools_per_turn` | 0（= `tool_call_threshold`） | turn reflect 最少工具数 |
| `EVOLUTION_REFLECT_TRIGGER` | — | 环境变量覆盖 trigger mode |

## Schema

- `sessions.last_reflect_turn_index` — 已 reflect 的最大 turn
- `idx_traces_session_turn` — `(session_id, turn_index)` 查询加速

## 文件变更

| 区域 | 文件 |
|------|------|
| Store | `TurnTraceCount`, `TracesForTurn`, `MarkReflectTurn`, `migrateP1` |
| Trigger | `internal/reflect/trigger.go` |
| Hooks | `user-prompt-expansion`, ingest 去重 |
| Prompt | `SkillsJSON`, `ListSummaries()` |
| CLI | `reflect --turn-index` |

## 验收

- [x] turn 工具数达标后，下一条 prompt 触发 reflect 且仅该 turn traces
- [x] reflect prompt 含 skill name + description
- [x] `/command` 经 UserPromptExpansion 写入 turn，Submit 重复不双写
- [x] `make test` / `make build` 通过
