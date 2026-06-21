# Evolution Plugin — Design Document

> Claude Code 插件：为 Agent 提供 Hermes 式自我进化能力（运行时学习 + 离线进化）

**Date:** 2026-06-21  
**Status:** Approved  
**Phase 1 Scope:** Skills (`SKILL.md`) only

---

## 1. Problem Statement

Claude Code 的 skills 是静态的——用户或团队手动编写后很少更新。Hermes Agent 展示了另一种范式：Agent 在使用中从执行轨迹学习，自动创建和改进 skills，并通过离线进化（GEPA 式反思搜索）批量优化。

本插件将类似能力带入 Claude Code 生态，以 **Claude Code Plugin** 形式分发，核心编排通过 hooks + Go CLI + `claude -p` 完成。

## 2. Goals & Non-Goals

### Goals

- **运行时学习**：会话中采集 tool call 轨迹，周期性回顾并自动写入 `.claude/skills/agent_created/`
- **离线进化**：基于历史 traces 多轮优化指定 skill，带门禁检查
- **安全回滚**：每次写入前 snapshot，支持 CLI 回滚
- **可分发**：自包含 plugin，`bin/evolution` 加入 PATH，hooks 自动编排

### Non-Goals (Phase 1)

- 进化 `.cursor/rules/`、hooks 配置、MCP tool 描述
- 完整 GEPA/DSPy Python 引擎移植
- 自动 git PR（Phase 1 直接写 `agent_created/`）
- MCP server 暴露（Phase 2）

## 3. Requirements Summary

| 维度 | 决策 |
|------|------|
| 能力范围 | 运行时学习 + 离线进化 |
| Phase 1 目标 | 仅 `SKILL.md` |
| 进化引擎 | `claude -p` 驱动，不绑死 Go |
| 合并策略 | 自动写入 `.claude/skills/agent_created/`，支持回滚 |
| 触发策略 | SessionEnd 归档 + 每 N 次 tool call 增量学习 + 手动/cron 离线进化 |
| 架构方案 | **方案 B**：Go CLI + Shell Hooks（MVP），预留 MCP（Phase 2） |

## 4. Architecture

### 4.1 High-Level Diagram

```mermaid
flowchart TB
    subgraph ClaudeCode["Claude Code Session"]
        CC[Claude Agent]
        Hooks[Plugin Hooks]
    end

    subgraph EvolutionPlugin["evolution-plugin"]
        CLI["evolution CLI (Go)"]
        DB[(SQLite traces)]
        SkillsDir[".claude/skills/agent_created/"]
        History[".claude/evolution/history/"]
    end

    CC -->|tool calls| Hooks
    Hooks -->|PostToolBatch / SessionEnd| CLI
    CLI --> DB
    CLI -->|threshold reached| ClaudeCLI["claude -p reflect"]
    ClaudeCLI -->|write skill| SkillsDir
    ClaudeCLI -->|snapshot before write| History
    CLI -->|manual: evolve| ClaudeCLI
    SkillsDir -->|loaded next session| CC
```

### 4.2 Component Responsibilities

| 组件 | 职责 | 实现 |
|------|------|------|
| **Trace Collector** | 接收 hook 事件，写入 SQLite | Go CLI `trace ingest` |
| **Runtime Curator** | 计数达阈值时触发增量回顾 | hooks + `evolution reflect` |
| **Session Archiver** | SessionEnd 归档 session summary | hooks + `evolution archive` |
| **Skill Writer** | 写入 agent_created，管理 snapshot | Go CLI `skill apply` |
| **Offline Evolver** | 多轮优化指定 skill | Go CLI `evolve` + `claude -p` |
| **Rollback Manager** | 版本历史与回滚 | Go CLI `rollback` / `list` |

### 4.3 Plugin Directory Structure

```
evolution-plugin/
├── .claude-plugin/
│   └── plugin.json
├── bin/
│   └── evolution                 # Go cross-compiled binary
├── hooks/
│   └── hooks.json
├── skills/
│   ├── curator/
│   │   └── SKILL.md              # 教 Claude 理解进化系统
│   └── evolve/
│       └── SKILL.md              # /evolution:evolve 离线进化入口
├── prompts/
│   ├── reflect-incremental.md    # 增量回顾（每 N 次 tool call）
│   ├── reflect-archive.md        # SessionEnd 轻量归档
│   ├── create-skill.md           # 从 trace 创建新 skill
│   └── evolve-skill.md           # 离线多轮进化
└── settings.json                 # 默认配置
```

### 4.4 Data Storage

**SQLite** — 默认路径：`<project>/.claude/evolution/traces.db`

| 表 | 字段 | 说明 |
|----|------|------|
| `traces` | id, session_id, turn, tool_name, input_summary, output_summary, success, skill_used, created_at | 单次 tool call 记录 |
| `sessions` | session_id, started_at, ended_at, summary, tool_count | 会话级元数据 |
| `skill_versions` | id, skill_name, content, source_session, version, created_at | skill 版本历史 |

**Filesystem**

- Skills 输出：`.claude/skills/agent_created/<name>/SKILL.md`
- Snapshots：`.claude/evolution/history/<name>/<timestamp>.md`
- 配置：`.claude/evolution/config.json`（可选，覆盖 plugin settings）

## 5. Runtime Flow

### 5.1 PostToolBatch Hook

触发时机：每批 parallel tool calls 完成后。

```
1. hook 将 event JSON 管道给: evolution trace ingest --event PostToolBatch --stdin
2. CLI 写入 traces 表，更新 session tool_count
3. 若 tool_count % N == 0 (默认 N=15):
   a. evolution snapshot create --all (备份将被修改的 skills)
   b. evolution reflect --mode incremental
      → 渲染 prompts/reflect-incremental.md + 最近 15 条 traces
      → claude -p ... --allowedTools Read,Write,Glob
      → evolution skill apply --from-stdout
```

### 5.2 SessionEnd Hook

```
1. evolution trace ingest --event SessionEnd --stdin
2. evolution archive --session <id>
   → 生成 session summary 写入 sessions 表
   → 可选轻量 reflect（不强制写 skill）
```

### 5.3 Sequence Diagram

```mermaid
sequenceDiagram
    participant U as User
    participant C as Claude
    participant H as PostToolBatch Hook
    participant E as evolution CLI
    participant DB as SQLite
    participant CL as claude -p

    U->>C: prompt
    C->>C: tool calls (batch)
    C->>H: PostToolBatch event
    H->>E: trace ingest
    E->>DB: append trace
    alt count % 15 == 0
        E->>E: snapshot existing skills
        E->>CL: reflect prompt + traces
        CL->>E: skill patch/create
        E->>E: apply to agent_created/
    end
    C->>U: response
```

## 6. Offline Evolution Flow

触发方式：

- Skill 命令：`/evolution:evolve --skill deploy-k8s --iterations 5`
- CLI：`evolution evolve --skill deploy-k8s --iterations 5`

流程：

```
1. 从 DB 查询 skill 相关 traces（成功 + 失败对比）
2. 合成 eval cases（若无足够 traces，提示用户先积累或手动提供）
3. FOR i in 1..iterations:
   a. claude -p 渲染 prompts/evolve-skill.md + 当前 skill + eval cases
   b. 生成候选 SKILL.md
   c. 跑门禁（见 §7）
   d. 保留 pareto-optimal 候选
4. 最优候选 → evolution skill apply
5. 旧版本 → history/
```

## 7. Guardrails

| 门禁 | 规则 | 检查方式 |
|------|------|----------|
| 大小限制 | SKILL.md ≤ 15KB | Go 字节计数 |
| 格式合法 | 有效 YAML frontmatter | Go parser |
| 写入隔离 | 只写 `agent_created/` | 路径校验 |
| 语义保持 | 不改变原 skill 目的 | reflect/evolve prompt 约束 + 可选 LLM judge |
| 版本历史 | 每次写入必有 snapshot | Writer 强制调用 |
| Dry-run | `--dry-run` 只输出 diff | CLI flag |

## 8. CLI Reference (MVP)

```bash
# Trace
evolution trace ingest --event <event> --stdin
evolution trace stats [--session <id>]

# Reflect (runtime)
evolution reflect --mode incremental|archive [--dry-run]
evolution archive --session <id>

# Skill management
evolution skill apply --from <file>|--from-stdout [--dry-run]
evolution snapshot create [--skill <name>] [--all]
evolution list [--skills]
evolution rollback --skill <name> [--to <timestamp>]

# Offline
evolution evolve --skill <name> [--iterations 5] [--dry-run]

# Utilities
evolution prompt render <template> [--traces-last N]
evolution init                              # 初始化 .claude/evolution/ 目录
```

## 9. Configuration

**plugin `settings.json` 默认值：**

```json
{
  "evolution": {
    "tool_call_threshold": 15,
    "skills_dir": ".claude/skills/agent_created",
    "history_dir": ".claude/evolution/history",
    "db_path": ".claude/evolution/traces.db",
    "max_skill_size_bytes": 15360,
    "reflect_on_session_end": true,
    "reflect_mode_session_end": "archive"
  }
}
```

环境变量覆盖：`EVOLUTION_THRESHOLD`, `EVOLUTION_DB_PATH`, `EVOLUTION_SKILLS_DIR`

## 10. Phase Roadmap

| Phase | 内容 | 交付物 |
|-------|------|--------|
| **P1 MVP** | trace 采集、incremental reflect、agent_created 写入、rollback | plugin + Go CLI |
| **P2** | offline evolve 多轮 + eval gate、MCP tools | MCP server 模式 |
| **P3** | skill 去重/curator 清理、跨项目共享、可选 git PR 模式 | curator skill + export |

## 11. Risks & Mitigations

| 风险 | 缓解 |
|------|------|
| reflect 阻塞会话 | hook 中异步后台执行 reflect（`&` + log） |
| 低质量 skill 污染 | guardrails + rollback + curator skill 定期清理 |
| claude -p 费用 | 可配置 threshold、dry-run、手动触发 |
| 并发写 skill | 文件锁 + 单 writer 进程 |
| cross-platform binary | Go cross-compile darwin/linux amd64+arm64 |

## 12. Alternatives Considered

| 方案 | 优点 | 缺点 | 结论 |
|------|------|------|------|
| A: 纯 Shell + JSONL | 零编译 | 查询弱、难 scale | PoC only |
| **B: Go CLI + Hooks** | 结构化存储、可分发 | 需维护 Go | **选用** |
| C: Go MCP + Hooks | 会话内交互 | Phase 1 过重 | Phase 2 |

## 13. Open Questions (Deferred)

- [ ] reflect 是否默认后台异步？（建议 P1 即异步）
- [ ] DB 放项目级 vs 全局 `~/.claude/`？（建议项目级，支持 `--global` flag）
- [ ] offline evolve 是否需要 embedding 相似 trace 检索？（Phase 2）

---

## Appendix: Hook Configuration Sketch

```json
{
  "hooks": {
    "PostToolBatch": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "\"${CLAUDE_PLUGIN_ROOT}/bin/evolution\" trace ingest --event PostToolBatch --stdin && \"${CLAUDE_PLUGIN_ROOT}/bin/evolution\" reflect --mode incremental --check-threshold"
          }
        ]
      }
    ],
    "SessionEnd": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "\"${CLAUDE_PLUGIN_ROOT}/bin/evolution\" trace ingest --event SessionEnd --stdin && \"${CLAUDE_PLUGIN_ROOT}/bin/evolution\" archive"
          }
        ]
      }
    ]
  }
}
```
