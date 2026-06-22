# Evolution Plugin — 架构与流程文档

> Claude Code 插件：为 Agent 提供 Hermes 式自我进化能力（运行时学习 + 离线进化）  
> **版本：** 0.1.0 · **Phase 1 范围：** 仅进化 `SKILL.md`

---

## 目录

1. [概述](#1-概述)
2. [系统架构](#2-系统架构)
3. [代码仓库结构](#3-代码仓库结构)
4. [核心组件](#4-核心组件)
5. [数据模型与存储](#5-数据模型与存储)
6. [运行时流程](#6-运行时流程)
7. [离线进化流程](#7-离线进化流程)
8. [配置体系](#8-配置体系)
9. [CLI 命令参考](#9-cli-命令参考)
10. [插件分发与安装](#10-插件分发与安装)
11. [并发控制与安全机制](#11-并发控制与安全机制)
12. [开发与测试](#12-开发与测试)
13. [路线图与已知限制](#13-路线图与已知限制)

---

## 1. 概述

### 1.1 问题

Claude Code 的 Skills 是静态的——编写后很少更新。Hermes Agent 展示了另一种范式：Agent 在使用中从执行轨迹学习，自动创建和改进 skills，并通过离线进化批量优化。

Evolution Plugin 将类似能力带入 Claude Code 生态，以 **Plugin + Go CLI + `claude -p`** 的形式实现。

### 1.2 核心能力

| 能力 | 说明 | 触发方式 |
|------|------|----------|
| **Trace 采集** | 记录每次 tool call 的输入/输出摘要 | PostToolBatch / SessionEnd Hook |
| **增量回顾** | 每 N 次 tool call 自动创建/更新 skill | 阈值触发 + 后台 `reflect` |
| **会话归档** | SessionEnd 时轻量回顾 | SessionEnd Hook |
| **离线进化** | 多轮迭代优化指定 skill | CLI / Skill 命令 |
| **版本回滚** | 写入前 snapshot，支持 CLI 回滚 | 手动 |

### 1.3 设计原则

- **Go CLI + Shell Hooks**（方案 B）：结构化存储、可跨平台分发
- **LLM 驱动进化**：通过 `claude -p` 执行 reflect/evolve，不绑死 Go 逻辑
- **写入隔离**：默认不覆盖用户自建 skill；用户可通过 `--force` 或 `allow_overwrite_user_skills` 配置显式允许
- **非阻塞**：reflect 在后台子进程运行，不阻塞 Claude Code 会话

---

## 2. 系统架构

### 2.1 总体架构图

```mermaid
flowchart TB
    subgraph CC["Claude Code 会话"]
        Agent[Claude Agent]
        Hooks[Plugin Hooks]
    end

    subgraph Plugin["evolution-plugin"]
        Bin["bin/evolution (Go CLI)"]
        Prompts["prompts/*.md"]
        Settings["settings.json"]
    end

    subgraph Project["项目目录 .claude/"]
        DB[(traces.db SQLite)]
        Skills["skills/<name>/"]
        History["evolution/history/"]
        Log["evolution/evolution.log"]
        Lock["evolution/.evolution.lock"]
    end

    subgraph External["外部进程"]
        ClaudeP["claude -p"]
    end

    Agent -->|tool calls| Hooks
    Hooks -->|stdin JSON| Bin
    Bin -->|ingest| DB
    Bin -->|threshold| Reflect["reflect (后台)"]
    Reflect -->|渲染 prompt| Prompts
    Reflect --> ClaudeP
    ClaudeP -->|JSON action| Bin
    Bin -->|Apply + snapshot| Skills
    Bin -->|snapshot| History
    Skills -->|下次会话加载| Agent
    Bin --> Log
    Bin --> Lock
```

### 2.2 分层职责

```mermaid
flowchart LR
    subgraph L1["编排层"]
        H1[PostToolBatch Hook]
        H2[SessionEnd Hook]
    end

    subgraph L2["CLI 层 (internal/cli)"]
        C1[hook]
        C2[trace ingest]
        C3[reflect / evolve]
        C4[skill / snapshot / rollback]
    end

    subgraph L3["领域层"]
        D1[hook 解析]
        D2[store SQLite]
        D3[reflect runner]
        D4[evolve runner]
        D5[skill writer]
        D6[guard 锁]
        D7[prompt 渲染]
    end

    subgraph L4["基础设施"]
        I1[config]
        I2[log]
    end

    H1 --> C1
    H2 --> C1
    C1 --> D1
    C1 --> D2
    C3 --> D3
    C3 --> D4
    C4 --> D5
    D3 --> D7
    D4 --> D7
    D3 --> D6
    D4 --> D6
    C1 --> I1
    C1 --> I2
```

### 2.3 组件职责表

| 组件 | 包路径 | 职责 |
|------|--------|------|
| **Trace Collector** | `internal/hook`, `internal/cli/ingest.go` | 解析 Hook JSON，写入 SQLite |
| **Hook Handler** | `internal/cli/hook.go` | 统一处理 PostToolBatch / SessionEnd |
| **Runtime Curator** | `internal/reflect` | 渲染 prompt、调用 `claude -p`、应用 skill |
| **Offline Evolver** | `internal/evolve` | 多轮迭代优化 skill |
| **Skill Writer** | `internal/skill` | 校验、snapshot、写入 `.claude/skills/<name>/` |
| **Store** | `internal/store` | SQLite CRUD（traces / sessions / skill_versions） |
| **Guard** | `internal/guard` | 文件锁、Hook 抑制、防递归 |
| **Prompt Renderer** | `internal/prompt` | Go template 渲染 prompt 模板 |
| **Config** | `internal/config` | 多级配置合并 |

---

## 3. 代码仓库结构

```
evolution/
├── cmd/evolution/              # CLI 入口
│   └── main.go
├── internal/
│   ├── cli/                    # Cobra 命令（hook, trace, reflect, evolve, skill…）
│   ├── config/                 # 配置加载与路径解析
│   ├── evolve/                 # 离线进化 runner
│   ├── guard/                  # 锁 + EVOLUTION_SUPPRESS_HOOKS
│   ├── hook/                   # Hook 事件 JSON 解析
│   ├── log/                    # 追加式日志
│   ├── prompt/                 # Prompt 模板渲染
│   ├── reflect/                # 运行时 reflect runner
│   ├── skill/                  # Skill 写入 / snapshot / rollback
│   └── store/                  # SQLite 存储
├── evolution-plugin/           # Claude Code 插件包（npm 发布）
│   ├── .claude-plugin/plugin.json
│   ├── bin/evolution           # 交叉编译二进制（或 postinstall 下载）
│   ├── hooks/hooks.json
│   ├── prompts/                # reflect / evolve prompt 模板
│   ├── skills/                 # curator / evolve 内置 skill
│   ├── settings.json           # 默认配置
│   ├── scripts/postinstall.js  # npm 安装时下载 GitHub Release 二进制
│   └── package.json
├── .claude-plugin/marketplace.json
├── docs/
│   ├── ARCHITECTURE.md         # 本文档
│   ├── RELEASING.md
│   └── plans/                  # 设计文档
├── Makefile
└── go.mod
```

### 3.1 插件目录结构（用户项目侧）

Claude Code 只扫描 `.claude/skills/` 下的**直接子目录**（每个子目录含 `SKILL.md`），不支持嵌套子目录。因此 evolution 写入的路径必须是：

```
.claude/skills/<skill-name>/SKILL.md
```

完整项目布局：

```
<project>/
├── .claude/
│   ├── skills/
│   │   ├── <user-skill>/             # 用户自建 skill（不会被 evolution 覆盖）
│   │   │   └── SKILL.md
│   │   └── <evolved-skill>/          # evolution 自动创建/更新的 skill
│   │       └── SKILL.md              # frontmatter 含 evolution_version
│   └── evolution/
│       ├── traces.db               # SQLite 轨迹库
│       ├── evolution.log           # 运行日志
│       ├── config.json             # 可选：项目级配置覆盖
│       ├── history/                # skill snapshot 历史
│       │   └── <skill-name>/
│       │       └── 20260621T120000Z.md
│       └── .evolution.lock         # 运行时锁文件
```

> **区分方式：** evolution 管理的 skill 在 YAML frontmatter 中包含 `evolution_version` 字段。`evolution list` 只列出这类 skill。
>
> **写入规则（默认保护用户 skill，由用户决定是否放开）：**
> | 场景 | 行为 |
> |------|------|
> | 新建（目标路径不存在） | ✅ 写入，并自动补上 `evolution_version` |
> | 更新（已存在且含 `evolution_version`） | ✅ 先 snapshot 旧版本，再覆盖写入 |
> | 覆盖用户自建 skill（已存在但无 `evolution_version`） | ⚠️ 默认拒绝；用户显式允许后可覆盖 |
>
> **让用户决定的方式：**
> - **单次：** CLI 加 `--force`（`reflect` / `evolve` / `skill apply`）
> - **项目级：** `.claude/evolution/config.json` 设置 `"allow_overwrite_user_skills": true`
>
> 自动触发的 hook reflect **不会**带 `--force`，因此后台增量学习默认仍不会动用户自建 skill。

---

## 4. 核心组件

### 4.1 Hook 事件解析 (`internal/hook`)

Hook 从 stdin 接收 JSON。Claude Code 的 **PostToolBatch** / **UserPromptSubmit** payload 含 `transcript_path`、`cwd` 等；**P0 起**通过 `UserPromptSubmit` hook 采集用户 prompt，并在 ingest trace 时关联到 `session_turns`。

#### 4.1.1 采集范围（P0 之后）

```mermaid
flowchart LR
    subgraph HookPayload["Claude Code Hook Payload"]
        T[transcript_path]
        U[UserPromptSubmit.prompt]
        TC[PostToolBatch.tool_calls]
        S[session_id / cwd]
    end

    subgraph Stored["已入库"]
        ST[session_turns.user_prompt]
        TR[traces + user_prompt + turn_index]
        SS[sessions.summary / tool_count]
    end

    subgraph Missing["未入库"]
        T
        A[assistant 回复全文]
        SU[skill_used]
    end

    U --> ST
    ST --> TR
    TC --> TR
    S --> TR
    S --> SS
```

**决策模型（任务驱动）：**

```mermaid
flowchart TD
    Task[用户 prompt] --> Eval{该 turn 的 tool 序列是否形成可复用 workflow?}
    Traces[按 turn 分组的 traces] --> Eval
    Eval -->|是| Create[create / patch skill]
    Eval -->|否| Skip[skip]
```

reflect 输入为 **Tasks JSON**（按 turn 分组）+ skill 列表；`TracesJSON` 仅在 `--dry-run` 或 `prompt render --include-raw-traces` 时输出。

#### 4.1.2 解析流程

```mermaid
flowchart TD
    A[Hook JSON] --> B{事件类型}

    B -->|UserPromptSubmit| UPS[ParseUserPromptSubmit]
    UPS --> ST[RecordUserPrompt → session_turns]
    ST --> SESS[更新 sessions.current_turn_index]

    B -->|PostToolBatch| C[ParsePostToolBatch]
    C --> C1["tool_calls[] 或 tool_uses[]"]
    C1 --> G[Trace 列表 + turn 上下文]
    G --> H[FilterSelfTraces]
    H --> I[IngestTrace]

    B -->|SessionEnd| D[ParseSessionEnd]
    D --> K[EndSession + 可选 archive reflect]

    UPS -.->|fail-open| LOG1[错误写 log，exit 0]
    I -.->|fail-open| LOG2[错误写 log，exit 0]
```

**Hook 可靠性（P0.1）：** `UserPromptSubmit` / `SessionEnd` / `PostToolBatch` 采集失败时 **永远 exit 0**，避免阻塞 Claude Code 会话（UserPromptSubmit 失败会 reject 用户 prompt）。

**PostToolBatch — 字段入库：**

| 字段 | Hook 提供 | 是否入库 |
|------|-----------|----------|
| `session_id` | ✅ | ✅ |
| `transcript_path` | ✅ | ❌（P2 可选索引） |
| `cwd` | ✅ | ❌ |
| `tool_calls[]` / `tool_uses[]` | ✅ | ✅（摘要 ≤500 字符） |
| 用户 prompt | ✅（UserPromptSubmit） | ✅ → `session_turns` + `traces.user_prompt` |

**Turn 关联规则：** trace ingest 时读取 `sessions.current_turn_index`；若无有效 turn（`turn_index < 0` 或无 prompt），trace 保持 `turn_index = -1`，不冒充 turn 0。

**SessionEnd：**

| 字段 | 说明 |
|------|------|
| `session_id` | 会话 ID |
| `summary` | 会话摘要 → `sessions.summary`；archive reflect 与 Tasks JSON 一并传入 |

**每条 trace：** `tool_name`, `input_summary`, `output_summary`, `success`, `user_prompt`, `turn_index`

**自引用过滤：** `FilterSelfTraces` / `IsSelfReferentialPrompt` 排除 evolution 自身触发的采集。

#### 4.1.3 对 reflect 的影响

- **输入：** Tasks JSON + evolution skill 摘要 JSON（`name` + `description` 截断）+ archive 模式的 session summary
- **触发（P1）：** 默认 `reflect_trigger_mode: turn` — 在 **turn 结束**（下一条 `UserPromptSubmit` / `UserPromptExpansion` 或 `SessionEnd`）时，若该 turn 工具数 ≥ `min_tools_per_turn`（默认等于 `tool_call_threshold`），对该 turn 做 incremental reflect；`sessions.last_reflect_turn_index` 防重复
- **legacy：** `reflect_trigger_mode: tool_count` 时仍可在 PostToolBatch 按全局 tool count 触发
- **无任务上下文时：** `HasUserTaskContext=false`，prompt 提示 curator 谨慎从 tool 模式推断

**Slash command 采集（P1）：** `UserPromptExpansion` hook 写入 turn prompt（与 Submit 去重）；见 [2026-06-22-p1-turn-trigger.md](./plans/2026-06-22-p1-turn-trigger.md)

**后续：** eval gate — 见 [HERMES-SELF-EVOLUTION.md](./HERMES-SELF-EVOLUTION.md)

### 4.2 Reflect Runner (`internal/reflect`)

运行时回顾的核心流程：

1. 获取文件锁（`guard.Acquire`）
2. 确定 session（参数或最近 trace）
3. 检查阈值（`CheckThreshold` 模式）
4. 读取最近 N 条 traces + 已有 skill 列表
5. 渲染 `reflect-incremental.md` 或 `reflect-archive.md`
6. 调用 `claude -p <prompt> --output-format json`
7. 解析 JSON action，调用 `skill.Writer.Apply`
8. 记录 `skill_versions` 到 DB

> 步骤 4–5 使用 **Tasks JSON**（按 user turn 分组）；原始 TracesJSON 仅 dry-run 调试时包含（见 P0.1）。

**Claude 期望的 JSON 输出：**

```json
{"action":"skip"}
```

或

```json
{
  "action": "create|patch",
  "skill_name": "deploy-k8s",
  "content": "---\ndescription: ...\n---\n\n# Skill body"
}
```

### 4.3 Evolve Runner (`internal/evolve`)

离线多轮进化：

1. 获取文件锁
2. 读取当前 skill（不存在则创建 stub frontmatter）
3. 读取全局最近 traces（`threshold * 2` 条）
4. FOR i = 1..iterations：
   - 渲染 `evolve-skill.md`
   - 调用 `claude -p`
   - 解析 `{"content": "..."}` 更新 best candidate
5. 最终 `writer.Apply` 写入

### 4.4 Skill Writer (`internal/skill`)

写入前校验：

| 规则 | 实现 |
|------|------|
| 路径安全 | skill name 不含 `..` 或 `/` |
| 大小限制 | ≤ `max_skill_size_bytes`（默认 15360） |
| 格式 | 必须含 YAML frontmatter（`---\n...\n---\n`） |
| Snapshot | 覆盖写入前自动备份到 `history/<name>/<timestamp>.md` |
| Frontmatter 补全 | 缺失时自动添加 `name`, `description`, `evolution_version`, `created_at` |

### 4.5 Store (`internal/store`)

- 驱动：`modernc.org/sqlite`（纯 Go，无 CGO）
- PRAGMA：`journal_mode=WAL`, `busy_timeout=5000`
- Schema 嵌入：`//go:embed schema.sql`

---

## 5. 数据模型与存储

### 5.1 ER 图

```mermaid
erDiagram
    traces {
        INTEGER id PK
        TEXT session_id
        INTEGER turn
        TEXT tool_name
        TEXT input_summary
        TEXT output_summary
        INTEGER success
        TEXT skill_used
        TEXT created_at
    }

    sessions {
        TEXT session_id PK
        TEXT started_at
        TEXT ended_at
        TEXT summary
        INTEGER tool_count
    }

    skill_versions {
        INTEGER id PK
        TEXT skill_name
        TEXT content
        TEXT source_session
        INTEGER version
        TEXT created_at
    }

    sessions ||--o{ traces : "session_id"
    sessions ||--o{ skill_versions : "source_session"
```

### 5.2 表说明

| 表 | 用途 | 关键操作 |
|----|------|----------|
| `traces` | 单次 tool call 记录 | `IngestTrace`, `RecentTraces` |
| `sessions` | 会话元数据 + tool_count | `IngestTrace` 递增, `EndSession` 归档 |
| `skill_versions` | skill 版本历史（DB 侧） | `SaveSkillVersion`, `ListSkillVersions` |

> **注意：** 文件系统 snapshot（`history/`）与 DB `skill_versions` 是两套版本记录。回滚 CLI 使用文件系统 snapshot；DB 记录用于审计与后续 Phase 功能。

### 5.3 tool_count 计数逻辑

每次 `IngestTrace` 在同一事务中：

```sql
INSERT INTO sessions (session_id, started_at, tool_count)
VALUES (?, ?, 1)
ON CONFLICT(session_id) DO UPDATE SET tool_count = tool_count + 1
```

阈值判断：`count % tool_call_threshold == 0`（默认 N=15）。

---

## 6. 运行时流程

### 6.1 PostToolBatch 完整流程

```mermaid
sequenceDiagram
    participant U as User
    participant C as Claude Agent
    participant H as PostToolBatch Hook
    participant E as evolution CLI
    participant DB as SQLite
    participant BG as reflect 子进程
    participant CL as claude -p

    U->>C: prompt（用户任务）
    Note over C,H: PostToolBatch payload 含 transcript_path，但 evolution 未采集
    C->>C: parallel tool calls
    C->>H: PostToolBatch JSON (stdin)
    H->>E: hook post-tool-batch

    E->>E: ShouldSkipHooks? → 否
    E->>E: ParsePostToolBatch + FilterSelfTraces
    E->>DB: IngestTrace (每条)
    E->>DB: SessionToolCount

    alt count % 15 != 0
        E-->>H: exit 0
    else count % 15 == 0
        E->>E: IsLocked? → 否
        E->>BG: detachReflect (后台)
        Note over BG: EVOLUTION_SUPPRESS_HOOKS=1
        BG->>DB: RecentTraces (last 15，仅 tool 摘要)
        Note over BG,CL: 无 user prompt / task 上下文
        BG->>CL: reflect-incremental prompt
        CL-->>BG: JSON action
        alt action != skip
            BG->>BG: snapshot + Apply skill
            BG->>DB: SaveSkillVersion
        end
    end

    C->>U: response
```

**Hook 配置**（`evolution-plugin/hooks/hooks.json`）：

```json
{
  "hooks": {
    "PostToolBatch": [{
      "hooks": [{
        "type": "command",
        "command": "\"${CLAUDE_PLUGIN_ROOT}/bin/evolution\" hook post-tool-batch"
      }]
    }]
  }
}
```

### 6.2 SessionEnd 流程

```mermaid
sequenceDiagram
    participant C as Claude Agent
    participant H as SessionEnd Hook
    participant E as evolution CLI
    participant DB as SQLite
    participant BG as reflect 子进程

    C->>H: SessionEnd JSON
    H->>E: hook session-end
    E->>E: ParseSessionEnd
    E->>DB: EndSession (summary + tool_count)
    
    alt reflect_on_session_end == false
        E-->>H: exit 0
    else reflect_on_session_end == true
        E->>E: IsLocked? → 否
        E->>BG: detachReflect --mode archive
        BG->>DB: RecentTraces
        BG->>BG: reflect-archive prompt → claude -p
    end
```

### 6.3 后台 Reflect 机制

`detachReflect` 实现非阻塞：

1. 获取当前 `evolution` 可执行文件路径
2. 启动子进程：`evolution reflect --mode <mode> [--check-threshold] [--session-id <id>]`
3. 子进程环境设置 `EVOLUTION_SUPPRESS_HOOKS=1`（防止 `claude -p` 触发的 tool call 再次进入 hook）
4. stdout/stderr 重定向到 `evolution.log`
5. 父进程立即返回，不等待子进程

```mermaid
stateDiagram-v2
    [*] --> HookRunning: PostToolBatch / SessionEnd
    HookRunning --> IngestDone: trace 写入完成
    IngestDone --> Idle: 未达阈值
    IngestDone --> CheckLock: 达到阈值
    CheckLock --> Idle: 已有锁
    CheckLock --> SpawnReflect: 无锁
    SpawnReflect --> Idle: 立即返回
    SpawnReflect --> ReflectRunning: 后台子进程
    ReflectRunning --> AcquireLock: guard.Acquire
    AcquireLock --> CallClaude: 渲染 + claude -p
    CallClaude --> ApplySkill: action != skip
    CallClaude --> ReleaseLock: action == skip
    ApplySkill --> ReleaseLock: snapshot + write
    ReleaseLock --> [*]
```

---

## 7. 离线进化流程

### 7.1 触发方式

- **CLI：** `evolution evolve --skill <name> --iterations 5`
- **Skill 命令：** `/evolution:evolve`（通过 `evolution-plugin/skills/evolve/SKILL.md`）

### 7.2 流程图

```mermaid
flowchart TD
    A["evolution evolve --skill X --iterations N"] --> B[Acquire lock]
    B --> C[Read current SKILL.md]
    C --> D[RecentTraces global, limit=threshold*2]
    D --> E{iteration < N?}
    E -->|yes| F[Render evolve-skill.md]
    F --> G[claude -p]
    G --> H[Parse content → update best]
    H --> E
    E -->|no| I[writer.Apply best]
    I --> J[Release lock]
```

### 7.3 Prompt 模板

| 模板 | 用途 | 关键变量 |
|------|------|----------|
| `reflect-incremental.md` | 增量回顾 | `TracesJSON`, `SkillNames`, `Threshold` |
| `reflect-archive.md` | 会话归档 | `TracesJSON` |
| `evolve-skill.md` | 离线进化 | `SkillName`, `Content`, `Iteration`, `TracesJSON` |

---

## 8. 配置体系

### 8.1 合并优先级

```mermaid
flowchart TD
    A[硬编码默认值] --> B[plugin settings.json]
    B --> C["project .claude/evolution/config.json"]
    C --> D[环境变量]
    D --> E[resolvePaths 绝对路径]
```

### 8.2 默认值

| 配置项 | 默认值 | 环境变量 |
|--------|--------|----------|
| `tool_call_threshold` | 15 | `EVOLUTION_THRESHOLD` |
| `skills_dir` | `.claude/skills` | `EVOLUTION_SKILLS_DIR` |
| `history_dir` | `.claude/evolution/history` | — |
| `db_path` | `.claude/evolution/traces.db` | `EVOLUTION_DB_PATH` |
| `log_path` | `.claude/evolution/evolution.log` | — |
| `max_skill_size_bytes` | 15360 (15KB) | — |
| `reflect_on_session_end` | true | — |
| `allow_overwrite_user_skills` | false | — |

### 8.3 运行时环境变量

| 变量 | 设置方 | 作用 |
|------|--------|------|
| `CLAUDE_PLUGIN_ROOT` | Claude Code | 插件根目录，加载 settings.json 和 prompts |
| `CLAUDE_PROJECT_DIR` | Claude Code | 项目目录，解析相对路径 |
| `EVOLUTION_SUPPRESS_HOOKS=1` | evolution 子进程 | 跳过 hook ingest/reflect |
| `EVOLUTION_SKIP_POSTINSTALL=1` | 开发者 | 跳过 npm postinstall 二进制下载 |

---

## 9. CLI 命令参考

### 9.1 命令树

```
evolution
├── init                          # 初始化目录和数据库
├── hook
│   ├── post-tool-batch           # Hook 入口：ingest + 阈值 reflect
│   └── session-end               # Hook 入口：ingest + archive reflect
├── trace
│   ├── ingest --event <name>     # 手动 ingest（stdin）
│   └── stats                     # 显示 trace 总数
├── reflect
│   ├── --mode incremental|archive
│   ├── --check-threshold
│   ├── --dry-run
│   └── --session-id <id>
├── archive                         # 手动 archive reflect
├── skill apply [--from|--from-stdin] [--dry-run]
├── snapshot [--skill|--all]
├── rollback --skill <name>
├── list                            # 列出 evolution 管理的 skills
├── evolve --skill <name> [--iterations N] [--dry-run]
└── prompt render <template> [--traces-last N]
```

### 9.2 常用操作示例

```bash
# 初始化项目
evolution init

# 查看 trace 统计
evolution trace stats

# 预览 reflect prompt（不调用 claude）
evolution reflect --mode incremental --dry-run

# 列出自动创建的 skills
evolution list

# 回滚 skill 到上一个 snapshot
evolution rollback --skill deploy-k8s

# 离线进化 5 轮
evolution evolve --skill deploy-k8s --iterations 5

# 渲染 prompt 模板调试
evolution prompt render reflect-incremental --traces-last 15
```

---

## 10. 插件分发与安装

### 10.1 分发链路

```mermaid
flowchart LR
    A[Go 源码] -->|make release-build| B[GitHub Release]
    B -->|4 平台二进制| C[npm postinstall]
    C --> D["@lengzhao/claude-code-evolution"]
    D --> E[Claude Code Marketplace]
    E --> F[用户 /plugin install]
```

### 10.2 安装路径

**推荐（Marketplace）：**

```text
/plugin marketplace add lengzhao/evolution
/plugin install evolution@lengzhao-evolution
```

**npm 直接安装：**

```bash
npm install @lengzhao/claude-code-evolution
```

postinstall 从 `https://github.com/lengzhao/evolution/releases/download/v<version>/evolution-<platform>` 下载二进制到 `evolution-plugin/bin/evolution`。

### 10.3 支持平台

| 平台 | 资产名 |
|------|--------|
| macOS ARM64 | `evolution-darwin-arm64` |
| macOS x64 | `evolution-darwin-amd64` |
| Linux ARM64 | `evolution-linux-arm64` |
| Linux x64 | `evolution-linux-amd64` |

---

## 11. 并发控制与安全机制

### 11.1 文件锁

- 路径：`.claude/evolution/.evolution.lock`
- 内容：持有锁的进程 PID
- 创建：`O_CREATE | O_EXCL`（原子）
- Stale 检测：PID 不存在则视为过期锁并清除

```mermaid
flowchart TD
    A[reflect / evolve 开始] --> B{锁文件存在?}
    B -->|否| C[创建锁 O_EXCL]
    B -->|是| D{PID 存活?}
    D -->|是| E[ErrBusy → 跳过]
    D -->|否| F[删除 stale 锁 → 重试]
    C --> G[执行操作]
    G --> H[defer 删除锁]
```

### 11.2 Hook 抑制链

防止 evolution 触发自身 infinite loop：

```
Hook → ingest → detachReflect
                    ↓
              reflect 子进程 (EVOLUTION_SUPPRESS_HOOKS=1)
                    ↓
              claude -p (EVOLUTION_SUPPRESS_HOOKS=1)
                    ↓
              claude 的 tool calls → Hook → ShouldSkipHooks() → no-op
```

### 11.3 写入隔离

- Skill 写入 `.claude/skills/<name>/`（Claude Code 可发现路径）
- 默认不覆盖无 `evolution_version` 的用户 skill；`--force` 或 `allow_overwrite_user_skills` 由用户显式放开
- skill name 路径遍历检查
- 大小 + frontmatter 校验

### 11.4 日志

所有关键操作写入 `.claude/evolution/evolution.log`：

```
2026-06-21T12:00:00Z [INFO] threshold reached session=abc count=15, starting reflect
2026-06-21T12:00:01Z [INFO] background reflect started pid=12345 session=abc
2026-06-21T12:00:30Z [ERROR] post-tool-batch ingest: ...
```

---

## 12. 开发与测试

### 12.1 本地构建

```bash
make test           # go test ./...
make build          # → evolution-plugin/bin/evolution
make release-build  # → dist/evolution-{platform}
```

### 12.2 项目初始化

```bash
evolution init      # 创建 .claude/evolution/ 目录和 traces.db
```

### 12.3 CI

- **CI workflow**：`go test ./...` + 交叉编译 smoke test
- **Release workflow**：测试 → 4 平台编译 → GitHub Release → npm publish

详见 [RELEASING.md](./RELEASING.md)。

### 12.4 测试覆盖

| 包 | 测试文件 | 覆盖点 |
|----|----------|--------|
| `internal/hook` | `event_test.go`, `filter_test.go` | JSON 解析、自引用过滤 |
| `internal/store` | `store_test.go` | CRUD、计数 |
| `internal/skill` | `writer_test.go` | 校验、snapshot、rollback |
| `internal/guard` | `guard_test.go` | 锁 acquire/release |
| `internal/config` | `config_test.go` | 配置合并 |
| `internal/reflect` | `runner_test.go` | reflect 流程（mock claude） |
| `internal/cli` | `ingest_test.go`, `root_test.go` | CLI 集成 |

---

## 13. 路线图与已知限制

### 13.1 Phase 路线图

| Phase | 内容 | 状态 |
|-------|------|------|
| **P1 MVP** | trace 采集、incremental reflect、skills 写入、rollback | ✅ 已实现 |
| **P2** | eval gate、MCP tools | 🔄 evolve 基础版已实现；**P0 任务上下文** ✅ 已实现 |
| **P3** | skill 去重/curator 清理、跨项目共享、git PR 模式 | 📋 规划中 |

### 13.2 当前已知限制

| 限制 | 说明 |
|------|------|
| **无 assistant 上下文 / skill_used** | 仅有 user prompt + tool 摘要；未解析 transcript |
| 仅进化 SKILL.md | 不涉及 rules、hooks、MCP 描述 |
| evolve 无 eval gate | 当前为简单迭代取最后候选，无 pareto 筛选 |
| rollback 仅最近 snapshot | 不支持 `--to <timestamp>` 指定版本 |
| 项目级 DB | 默认 per-project，无 `--global` flag |
| archive 与 ingest 合并 | SessionEnd hook 同时 ingest + reflect，无独立轻量 archive-only 路径 |

### 13.3 相关文档

- [Hermes Agent 自我进化参考分析](./HERMES-SELF-EVOLUTION.md)
- [P0：任务上下文采集方案](./plans/2026-06-22-p0-task-context-collection.md)
- [设计文档（原始 spec）](./plans/2026-06-21-evolution-plugin-design.md)
- [发布流程](./RELEASING.md)
- [README](../README.md)
