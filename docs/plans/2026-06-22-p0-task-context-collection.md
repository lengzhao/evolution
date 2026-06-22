# P0：任务上下文采集 — 实现方案

> 基于 [HERMES-SELF-EVOLUTION.md](../HERMES-SELF-EVOLUTION.md) 与 [ARCHITECTURE.md](../ARCHITECTURE.md) §4.1 的差距分析，补齐 reflect / evolve 所需的 **用户任务上下文**。  
> **Date:** 2026-06-22 · **Status:** Implemented · **P0.1:** fail-open hooks, turn_index 语义, reflect prompt 精简

---

## 目录

1. [问题与目标](#1-问题与目标)
2. [方案选型](#2-方案选型)
3. [数据模型](#3-数据模型)
4. [采集流程](#4-采集流程)
5. [Hook 与 CLI 变更](#5-hook-与-cli-变更)
6. [Reflect / Evolve Prompt 升级](#6-reflect--evolve-prompt-升级)
7. [配置与安全](#7-配置与安全)
8. [实现任务拆分](#8-实现任务拆分)
9. [测试计划](#9-测试计划)
10. [验收标准](#10-验收标准)
11. [后续（非 P0）](#11-后续非-p0)

---

## 1. 问题与目标

### 1.1 现状

Phase 1 的 reflect 输入仅为：

```
Recent traces (JSON)  +  Existing skill names
```

缺少 **「用户想做什么」**，curator 只能从 tool 输入/输出反推意图，导致：

- 阈值触发（每 15 次 tool call）不对应完整任务边界
- 难以区分「一次性调试」与「可复用 workflow」
- archive reflect 虽有 `sessions.summary`，但未与 traces 按 turn 对齐

### 1.2 P0 目标

| 目标 | 说明 |
|------|------|
| **G1** | 每条 trace 可关联到触发它的 **用户 prompt**（或等价 task 单元） |
| **G2** | reflect prompt 改为 **「任务 + traces」** 联合决策 |
| **G3** | 不阻塞 Claude Code 会话（hook 快速返回，与现有 reflect 后台策略一致） |
| **G4** | 现有 DB 可迁移，旧 trace 的 `user_prompt` 为空仍可用 |

### 1.3 非目标（P0 不做）

- transcript 全文解析 / assistant 消息抽取
- `skill_used` 自动填充（留 P1）
- 基于任务边界的动态阈值（仍用 `tool_call_threshold`）
- LLM 生成 `task_summary`（可选 P0.5）

---

## 2. 方案选型

Claude Code Hook 提供的相关字段（[Hooks reference](https://code.claude.com/docs/en/hooks)）：

| 事件 | 任务相关字段 | 特点 |
|------|-------------|------|
| **UserPromptSubmit** | `prompt` | 用户提交的原话；**最直接** |
| **PostToolBatch** | `transcript_path`, `tool_calls[]` | 有 transcript 路径，但不含 inline prompt |
| **SessionEnd** | `summary` | 会话级摘要，粒度粗 |

### 2.1 推荐方案：**UserPromptSubmit + trace 反规范化**

```mermaid
flowchart LR
    UPS[UserPromptSubmit Hook] -->|prompt 入库| ST[session_turns 表]
    PTB[PostToolBatch Hook] -->|trace + 当前 turn 的 prompt| TR[traces 表]
    ST --> PTB
    REF[reflect] -->|读取| TR
    REF -->|可选| SE[sessions.summary]
```

**理由：**

1. `UserPromptSubmit` 直接提供 `prompt`，无需解析 `.jsonl` transcript
2. PostToolBatch 时把 **当前 turn 的 user_prompt** 写入每条 trace，reflect 查询简单
3. 与 Hermes 运行时决策模型对齐：先有任务意图，再评估 tool 序列是否完成该任务

### 2.2 备选方案（不采用为 P0 主路径）

| 方案 | 优点 | 缺点 |
|------|------|------|
| 仅存 `transcript_path`，reflect 时读文件 | 信息最全 | I/O 重、格式耦合、reflect 变慢、路径可能失效 |
| 仅 SessionEnd `summary` | 改动小 | 无法按 turn 对齐 traces |
| UserPromptExpansion 一并采集 | 覆盖 slash command | 与 UserPromptSubmit 重复，P1 再补 |

### 2.3 PostToolBatch 解析对齐

官方 schema 使用 `tool_calls[]`（`tool_name`, `tool_input`, `tool_response`）。  
当前代码解析 `tool_uses[]` — **P0 一并兼容两种字段名**，避免升级 Claude Code 后丢 trace。

---

## 3. 数据模型

### 3.1 新增表 `session_turns`

表示会话内每一次用户提交（一个 **task 单元**）：

```sql
CREATE TABLE IF NOT EXISTS session_turns (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id TEXT NOT NULL,
    turn_index INTEGER NOT NULL,          -- 会话内从 0 递增
    user_prompt TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    UNIQUE(session_id, turn_index)
);

CREATE INDEX IF NOT EXISTS idx_session_turns_session ON session_turns(session_id);
```

### 3.2 扩展 `traces` 表

```sql
ALTER TABLE traces ADD COLUMN user_prompt TEXT NOT NULL DEFAULT '';
ALTER TABLE traces ADD COLUMN turn_index INTEGER NOT NULL DEFAULT -1;
-- turn_index: 关联 session_turns.turn_index；-1 表示 P0 之前的历史数据
```

Go 模型扩展（`internal/store/models.go`）：

```go
type Trace struct {
    // ...existing...
    UserPrompt string
    TurnIndex  int   // session_turns.turn_index；-1 = unknown
}

type SessionTurn struct {
    ID         int64
    SessionID  string
    TurnIndex  int
    UserPrompt string
    CreatedAt  time.Time
}
```

### 3.3 `sessions` 表扩展（运行时指针）

便于 PostToolBatch ingest 时 O(1) 取当前 prompt：

```sql
ALTER TABLE sessions ADD COLUMN current_turn_index INTEGER NOT NULL DEFAULT -1;
```

 ingest 逻辑：每条 trace 写入 `user_prompt` + `turn_index` = 当前 session 的 `current_turn_index`。

### 3.4 迁移策略

1. `schema.sql` 更新为完整 DDL（新库直接创建）
2. 新增 `internal/store/migrate.go`：启动时检测列/表，执行 `ALTER TABLE` / `CREATE TABLE IF NOT EXISTS`
3. 旧 trace：`user_prompt=''`, `turn_index=-1` — reflect prompt 需兼容「无任务上下文」段落

### 3.5 Reflect 查询视图（逻辑）

增量 reflect 读取最近 N 条 traces 时，按 **turn_index 分组** 呈现（模板层或 Go 预处理）：

```json
{
  "tasks": [
    {
      "turn_index": 2,
      "user_prompt": "修复 deploy-k8s skill 在 staging 的失败",
      "traces": [
        {"tool_name": "Bash", "input_summary": "...", "success": true},
        {"tool_name": "Read", "input_summary": "...", "success": true}
      ]
    }
  ],
  "session_summary": "optional, archive mode only"
}
```

---

## 4. 采集流程

### 4.1 UserPromptSubmit

```mermaid
sequenceDiagram
    participant U as User
    participant CC as Claude Code
    participant H as UserPromptSubmit Hook
    participant E as evolution CLI
    participant DB as SQLite

    U->>CC: 提交 prompt
    CC->>H: JSON (session_id, prompt, ...)
    H->>E: hook user-prompt-submit
    E->>E: ShouldSkipHooks? / 截断 prompt
    E->>DB: INSERT session_turns (turn_index++)
    E->>DB: UPDATE sessions.current_turn_index
    E-->>H: exit 0（空 stdout，不注入上下文）
    CC->>CC: 继续处理 prompt
```

**要点：**

- Hook **必须** 快速返回（Claude Code 默认 timeout 30s；目标 <100ms）
- **不** 向 stdout 写 JSON context（避免污染主会话）
- 过滤：空 prompt、纯 whitespace、evolution 自身触发的 prompt（若可识别）

### 4.2 PostToolBatch（现有流程扩展）

```mermaid
sequenceDiagram
    participant CC as Claude Code
    participant H as PostToolBatch Hook
    participant E as evolution CLI
    participant DB as SQLite

    CC->>H: tool_calls batch JSON
    H->>E: hook post-tool-batch
    E->>DB: SELECT current_turn_index, user_prompt FOR session
    E->>DB: IngestTrace × N（附带 user_prompt, turn_index）
    alt threshold reached
        E->>E: detachReflect（不变）
    end
```

### 4.3 SessionEnd（小改）

archive reflect 时除 traces 外，传入：

- `sessions.summary`（已有）
- 按 turn 分组的 tasks JSON（新）

---

## 5. Hook 与 CLI 变更

### 5.1 `evolution-plugin/hooks/hooks.json`

```json
{
  "hooks": {
    "UserPromptSubmit": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "\"${CLAUDE_PLUGIN_ROOT}/bin/evolution\" hook user-prompt-submit"
          }
        ]
      }
    ],
    "PostToolBatch": [ "...existing..." ],
    "SessionEnd": [ "...existing..." ]
  }
}
```

### 5.2 新增 CLI 命令

```
evolution hook user-prompt-submit   # stdin: UserPromptSubmit JSON
```

实现位置：

| 文件 | 变更 |
|------|------|
| `internal/hook/event.go` | `ParseUserPromptSubmit`, 扩展 `ParsePostToolBatch` 支持 `tool_calls` |
| `internal/cli/hook.go` | `newHookUserPromptSubmitCmd`, `runHookUserPromptSubmit` |
| `internal/cli/ingest.go` | `case "UserPromptSubmit"` |
| `internal/store/store.go` | `RecordUserPrompt`, `CurrentTurnContext`, 扩展 `IngestTrace` / `RecentTraces` |
| `internal/store/migrate.go` | **新建** — schema 迁移 |
| `internal/prompt/render.go` | `ReflectData` 增加 `TasksJSON`, `SessionSummary` |

### 5.3 `ParseUserPromptSubmit` 草案

```go
type UserPromptEvent struct {
    SessionID string
    Prompt    string
    CWD       string
}

func ParseUserPromptSubmit(body []byte) (UserPromptEvent, error) {
    var env struct {
        SessionID string `json:"session_id"`
        Prompt    string `json:"prompt"`
        CWD       string `json:"cwd"`
    }
    // unmarshal, trim, truncate to maxUserPromptBytes
}
```

### 5.4 `ParsePostToolBatch` 兼容

```go
// 优先 tool_calls[]（官方），fallback tool_uses[] / tool_use（现有测试）
type toolCallEvent struct {
    ToolName     string          `json:"tool_name"`
    Name         string          `json:"name"`
    ToolInput    json.RawMessage `json:"tool_input"`
    ToolResponse json.RawMessage `json:"tool_response"`
    Input        json.RawMessage `json:"input"`
    Output       json.RawMessage `json:"output"`
    IsError      bool            `json:"is_error"`
}
```

---

## 6. Reflect / Evolve Prompt 升级

### 6.1 `reflect-incremental.md`（替换 Instructions 核心）

新增段落：

```markdown
## User tasks and tool traces

Each task is a user prompt followed by the tool calls Claude made while working on it.
Decide whether the **task as a whole** produced a reusable workflow—not isolated tools.

{{if .TasksJSON}}
## Tasks (JSON)
{{.TasksJSON}}
{{else}}
## Tasks
(no user prompts captured yet — infer cautiously from tool patterns only)
{{end}}

## Existing evolution-managed skills
{{range .SkillNames}}- {{.}}
{{else}}(none yet)
{{end}}

## Instructions
1. For each task, ask: did Claude complete a non-trivial, repeatable workflow?
2. Look for: repeated patterns across tasks, failure-then-fix sequences, multi-step procedures.
3. Prefer **patch** when an existing skill covers the same task class; **create** only for new classes.
4. Align with Hermes-style triggers: complex success (5+ tool calls), errors overcome, reusable procedure.
5. If nothing worth persisting, respond with JSON: `{"action":"skip"}`
...
```

### 6.2 `reflect-archive.md`

增加：

```markdown
## Session summary
{{.SessionSummary}}

## Tasks (JSON)
{{.TasksJSON}}
```

### 6.3 `evolve-skill.md`

增加可选段落：

```markdown
## Task context from traces (grouped)
{{.TasksJSON}}
```

### 6.4 Go 预处理 `NewReflectData`

```go
type ReflectData struct {
    TracesJSON     string // 保留：向后兼容 / debug
    TasksJSON      string // 新：按 turn 分组
    SessionSummary string // archive 模式
    SkillNames     []string
    Threshold      int
}

func BuildTaskGroups(traces []Trace, summary string) (tasksJSON string, err error)
```

---

## 7. 配置与安全

### 7.1 新增配置项

`evolution-plugin/settings.json` / `.claude/evolution/config.json`：

| 键 | 默认 | 说明 |
|----|------|------|
| `max_user_prompt_bytes` | 4096 | 入库截断上限 |
| `capture_user_prompts` | true | 关闭则 P0 行为回退 Phase 1 |

环境变量：`EVOLUTION_CAPTURE_PROMPTS=0`

### 7.2 隐私与合规

- 入库前 **截断** prompt（不存无限长用户输入）
- P0 **不做** secret 正则 redaction（Hermes sessiondb Importer 有参考，可 P0.5 复用）
- 文档注明：traces.db 可能含用户 prompt，勿提交 git / 注意 `.gitignore`

### 7.3 自引用过滤

UserPromptSubmit 时跳过明显 evolution 内部 prompt（如包含 `evolution reflect` 的 dry-run 测试 prompt）— 与 `FilterSelfTraces` 同理。

---

## 8. 实现任务拆分

| # | 任务 | 文件 | 估时 |
|---|------|------|------|
| T1 | Schema 迁移 + `session_turns` + traces 新列 | `schema.sql`, `migrate.go`, `store.go` | 0.5d |
| T2 | `ParseUserPromptSubmit` + 测试 | `hook/event.go`, `event_test.go` | 0.25d |
| T3 | `hook user-prompt-submit` + ingest | `cli/hook.go`, `ingest.go` | 0.25d |
| T4 | PostToolBatch 兼容 `tool_calls` + 写入 user_prompt | `hook/event.go`, `store.go` | 0.5d |
| T5 | `BuildTaskGroups` + `NewReflectData` | `prompt/render.go` | 0.25d |
| T6 | 更新三个 prompt 模板 | `evolution-plugin/prompts/*.md` | 0.25d |
| T7 | hooks.json 注册 UserPromptSubmit | `evolution-plugin/hooks/hooks.json` | 0.1d |
| T8 | 文档同步 | `ARCHITECTURE.md`, `HERMES-SELF-EVOLUTION.md` | 0.25d |
| T9 | 集成测试 + fixture | `ingest_test.go`, `reflect/runner_test.go` | 0.5d |

**建议顺序：** T1 → T2 → T3 → T4 → T5 → T6 → T7 → T9 → T8

---

## 9. 测试计划

### 9.1 单元测试

```go
// hook/event_test.go
TestParseUserPromptSubmit
TestParsePostToolBatch_tool_calls_format

// store/store_test.go
TestRecordUserPrompt_increments_turn_index
TestIngestTrace_attaches_current_prompt
TestMigrate_adds_columns_idempotent

// prompt/render_test.go
TestBuildTaskGroups_groups_by_turn_index
```

### 9.2 集成场景

| 场景 | 步骤 | 期望 |
|------|------|------|
| 单轮任务 | UPS → 3× PTB | 3 traces 同 user_prompt、同 turn_index |
| 多轮任务 | UPS → PTB → UPS → PTB | turn_index 递增，traces 分组正确 |
| 旧 DB 迁移 | 打开 Phase 1 db | 迁移成功，reflect 不 panic |
| reflect dry-run | 15 traces + prompts | prompt 含 Tasks JSON |
| capture off | `capture_user_prompts: false` | 行为等同 Phase 1 |

### 9.3 手动验证

```bash
evolution init
# 在 Claude Code 中执行若干 tool call
evolution prompt render reflect-incremental --traces-last 15
# 确认输出含 User tasks / Tasks JSON
```

---

---

## 10.1 P0.1 加固（已实现）

| 项 | 实现 |
|----|------|
| Hook fail-open | `UserPromptSubmit` / `SessionEnd` / `PostToolBatch` 错误只写 log，exit 0 |
| turn_index 语义 | 无有效 session turn 时保持 `-1`，不写入假的 turn 0 |
| HasUserTaskContext | 要求 `turn_index >= 0 && user_prompt != ""` |
| reflect prompt | 生产路径仅 Tasks JSON；`TracesJSON` 仅 `--dry-run` / `--include-raw-traces` |
| 文档 | ARCHITECTURE §4.1 与实现对齐 |

---

## 10. 验收标准

- [x] UserPromptSubmit hook 注册且默认开启
- [x] 新产生的 trace 带非空 `user_prompt`（在用户提交 prompt 后的 batch 中）
- [x] `evolution reflect --dry-run` 输出包含按 task 分组的 JSON
- [x] 旧 `traces.db` 迁移无数据丢失
- [x] PostToolBatch 同时支持 `tool_calls` 与 `tool_uses` payload
- [x] `make test` 全绿
- [x] ARCHITECTURE §4.1 与 P0 实现对齐
- [x] P0.1 fail-open / turn_index / prompt 精简

---

## 11. 后续（非 P0）

| 项 | 说明 |
|----|------|
| **P0.5** | Secret redaction；`UserPromptExpansion` 采集 slash command |
| **P1** | `skill_used` 从 Skill tool / transcript 填充 |
| **P1** | reflect 决策条件与 Hermes `skill_manage` description 完全对齐 |
| **P2** | 可选 transcript 解析补全 assistant 结论 |
| **P2** | 按 task 边界触发 reflect（替代纯 tool count） |

---

## 相关文档

- [HERMES-SELF-EVOLUTION.md](../HERMES-SELF-EVOLUTION.md) — §7 P0
- [ARCHITECTURE.md](../ARCHITECTURE.md) — §4.1.3
- [Claude Code Hooks reference](https://code.claude.com/docs/en/hooks) — UserPromptSubmit / PostToolBatch
