# Hermes Agent 自我进化 — 参考分析

> 梳理 [Hermes Agent](https://github.com/NousResearch/hermes-agent) 与 [hermes-agent-self-evolution](https://github.com/NousResearch/hermes-agent-self-evolution) 的自我进化逻辑，供 Evolution Plugin 设计与实现对齐参考。  
> **Evolution Plugin 版本：** 0.1.0 · **分析日期：** 2026-06-22

---

## 目录

1. [概述：三条并行链路](#1-概述三条并行链路)
2. [链路 A：运行时创建/更新 Skill](#2-链路-a运行时创建更新-skill)
3. [链路 B：Curator 后台维护](#3-链路-bcurator-后台维护)
4. [链路 C：离线 GEPA 进化](#4-链路-c离线-gepa-进化)
5. [Evolution Plugin 对照](#5-evolution-plugin-对照)
6. [决策模型：理想 vs Phase 1 现状](#6-决策模型理想-vs-phase-1-现状)
7. [落地建议优先级](#7-落地建议优先级)
8. [快速参考](#8-快速参考)
9. [相关文档与源码](#9-相关文档与源码)

---

## 1. 概述：三条并行链路

Hermes 的「自我进化」**不是单一机制**，而是三条职责分离的链路：

| 链路 | 谁决策 | 何时写 Skill | 引擎 | Evolution Plugin 对应 |
|------|--------|-------------|------|----------------------|
| **A 运行时** | 主 Agent（会话内） | 任务成功 / 踩坑后，Agent 主动调用 tool | `skill_manage` tool description | ❌ 未实现（靠 hook reflect 替代） |
| **B Curator** | 后台 fork Agent | 空闲 + 周期；合并 / 归档已有 skill | `CURATOR_REVIEW_PROMPT` | ❌ 未实现 |
| **C 离线 GEPA** | 人工 / CLI 触发 | 指定 skill 多轮优化 | DSPy + GEPA + eval cases | ⚠️ 简化版 `evolve` |

```mermaid
flowchart TB
    subgraph Runtime["链路 A：运行时（主 Agent 会话内）"]
        U1[用户任务] --> MA[Hermes 主 Agent]
        MA -->|skill_manage create/patch| SK1["~/.hermes/skills/<name>/"]
        MA -->|决策依据| TD[skill_manage 工具 description 内嵌 prompt]
    end

    subgraph Curator["链路 B：Curator 后台维护"]
        IDLE[Agent 空闲 ≥ min_idle_hours] --> CR{距上次运行 ≥ interval?}
        CR -->|是| AUTO[确定性生命周期: stale/archive]
        CR -->|consolidate=true| FORK[Aux 模型 fork Agent]
        FORK -->|CURATOR_REVIEW_PROMPT| SM[skill_manage patch/create/delete]
        SM --> SK2[合并/归档 agent-created skills]
    end

    subgraph Offline["链路 C：离线 GEPA 进化（独立 repo）"]
        CLI["evolve_skill --skill X"] --> DS[构建 EvalDataset]
        DS --> GEPA[DSPy.GEPA 多轮变异]
        GEPA --> GATE[约束门禁: size/growth/structure/pytest]
        GATE --> OUT[output/evolved_skill.md → PR]
    end

    SK1 --> Curator
    SK1 --> Offline
    TR[Execution traces / session history] --> Offline
    TR -.->|Evolution Plugin| REF[reflect-incremental]
    REF --> SK3[".claude/skills/<name>/"]
```

---

## 2. 链路 A：运行时创建/更新 Skill

### 2.1 触发时机

Hermes **没有**单独的 reflect prompt 文件驱动运行时创建；决策逻辑编码在 `skill_manage` 工具的 `description` 中（相当于给主 Agent 的 inline prompt）。

**Create when（创建）：**

- 复杂任务成功（5+ tool calls）
- 克服错误后找到可行路径
- 用户纠正后的方案有效
- 发现非平凡 workflow
- 用户明确要求「记住这个流程」

**Update when（更新）：**

- 指令过时 / 错误
- OS 特定失败
- 使用中发现的缺失步骤或坑
- **用了某 skill 但遇到问题未被覆盖 → 立即 patch**

**Skip when（跳过）：** 简单一次性任务

**额外行为：**

- 困难 / 迭代任务结束后 **主动提议** 保存为 skill
- create / delete 前 **需用户确认**（可配置 approval gate）

### 2.2 执行方式

主 Agent 调用 `skill_manage`（`tools/skill_manager_tool.py`）：

| action | 用途 | 输入 |
|--------|------|------|
| `create` | 新建 | 完整 `SKILL.md`（YAML frontmatter + body） |
| `patch` | 局部修改（首选） | `old_string` / `new_string` |
| `edit` | 全文重写 | 完整 content |
| `write_file` | 添加 references/templates/scripts | `file_path` + `file_content` |
| `delete` | 归档（非真删） | `absorbed_into` 声明合并目标 |

写入路径：`~/.hermes/skills/<name>/SKILL.md`。创建后调用 `mark_agent_created()`（`tools/skill_usage.py`），标记 `created_by: agent`，纳入 Curator 管理。

### 2.3 所需数据

| 数据 | 来源 | 用途 |
|------|------|------|
| 当前会话完整上下文 | 主 Agent 上下文窗口 | 判断任务是否值得沉淀 |
| 已有 skills 索引 | system prompt stable tier | 避免重复、决定 patch 哪个 |
| `skill_view()` 示例 | 磁盘上的现有 skill | 格式参考 |
| 用户确认 | 对话 | create/delete 门禁 |
| usage 记录 | `~/.hermes/skills/.skill_usage.json` | use/view/patch 计数、生命周期 |

**要点：** 运行时 **不依赖单独的 trace DB**；决策完全发生在主 Agent 推理链里，tool description 就是 prompt。

### 2.4 Tool Description 摘要（inline prompt）

`SKILL_MANAGE_SCHEMA.description` 核心片段：

```
Manage skills (create, update, delete). Skills are your procedural memory...

Create when: complex task succeeded (5+ calls), errors overcome,
user-corrected approach worked, non-trivial workflow discovered,
or user asks you to remember a procedure.

Update when: instructions stale/wrong, OS-specific failures,
missing steps or pitfalls found during use.
If you used a skill and hit issues not covered by it, patch it immediately.

After difficult/iterative tasks, offer to save as a skill.
Skip for simple one-offs. Confirm with user before creating/deleting.

Good skills: trigger conditions, numbered steps with exact commands,
pitfalls section, verification steps.
```

---

## 3. 链路 B：Curator 后台维护

Curator（`agent/curator.py`）解决 **skill 库膨胀与合并**，**不是**从 execution trace 自动创建 skill。

### 3.1 触发条件

| 配置项 | 默认值 | 说明 |
|--------|--------|------|
| `interval_hours` | 168（7 天） | 两次 Curator 运行最小间隔 |
| `min_idle_hours` | 2 | Agent 空闲时长 |
| `stale_after_days` | 30 | 标记 stale |
| `archive_after_days` | 90 | 自动 archive |
| `consolidate` | **false** | LLM 合并 pass 默认关闭 |

流程：

1. `maybe_run_curator()` — 空闲 + 距上次运行超过 interval
2. **确定性阶段**：`apply_automatic_transitions()` — stale / archive（无需 LLM）
3. **可选 LLM 阶段**（`curator.consolidate=true` 或 `hermes curator run --consolidate`）：fork aux 模型 Agent

### 3.2 Curator Prompt 核心逻辑

`CURATOR_REVIEW_PROMPT` 要点：

- **目标：** class-level umbrella skills，而非「一会话一 skill」
- **识别 prefix clusters**（如 `hermes-config-*`, `gateway-*`, `mcp-*`）
- **三种合并策略：**
  - **a) MERGE INTO EXISTING UMBRELLA** — patch 已有宽 skill + archive 兄弟
  - **b) CREATE NEW UMBRELLA** — `skill_manage action=create`
  - **c) DEMOTE TO references/templates/scripts** — 窄内容降级为子文件
- **硬规则：** 不碰 bundled / hub skills；不真删（只 archive）；不碰 pinned；不用 use_count 判断价值
- **输出：** 人类摘要 + YAML 结构化块（`consolidations` / `prunings`）

### 3.3 输入数据

| 数据 | 格式 |
|------|------|
| `agent_created_report()` | 每个 skill 的 name, state, pinned, activity_count, use_count, patch_count, last_activity_at |
| 候选 skill 全文 | 通过 `skills_list` / `skill_view` 读取 |
| Curator 状态 | `~/.hermes/skills/.curator_state` |

---

## 4. 链路 C：离线 GEPA 进化

独立仓库：[hermes-agent-self-evolution](https://github.com/NousResearch/hermes-agent-self-evolution)

### 4.1 触发方式

```bash
python -m evolution.skills.evolve_skill \
  --skill github-code-review \
  --iterations 10 \
  --eval-source synthetic   # synthetic | golden | sessiondb
```

### 4.2 完整流程

```mermaid
sequenceDiagram
    participant CLI as evolve_skill.py
    participant DS as DatasetBuilder
    participant DSPy as DSPy.GEPA
    participant CV as ConstraintValidator
    participant OUT as output/

    CLI->>CLI: load_skill(SKILL.md)
    CLI->>DS: 构建 eval dataset
    Note over DS: synthetic / golden JSONL / sessiondb 挖掘
    CLI->>CV: validate baseline
    CLI->>DSPy: compile(SkillModule, trainset, valset)
    Note over DSPy: GEPA 读 trace 理解失败原因，定向变异 skill_text
    DSPy-->>CLI: optimized_module.skill_text
    CLI->>CV: validate evolved (size/growth/structure)
    CLI->>CLI: holdout 评分 baseline vs evolved
    CLI->>OUT: evolved_skill.md + metrics.json
```

### 4.3 DSPy 模块与优化目标

GEPA 优化的不是独立 `.md` prompt 文件，而是 **SkillModule 里的 `skill_text` 参数**：

```python
class TaskWithSkill(dspy.Signature):
    """Complete a task following the provided skill instructions."""
    skill_instructions: str = dspy.InputField()
    task_input: str = dspy.InputField()
    output: str = dspy.OutputField()
```

Synthetic eval 生成 prompt（`SyntheticDatasetBuilder.GenerateTestCases`）：

> Given the full text of a skill/tool description, generate diverse test cases...  
> Output: JSON array of `{task_input, expected_behavior, difficulty, category}`

Fitness 用 `skill_fitness_metric` + LLM judge 对比 `expected_behavior` rubric。

### 4.4 所需数据

| 阶段 | 数据 | 说明 |
|------|------|------|
| 输入 skill | 当前 `SKILL.md` 全文 | frontmatter 保留，body 被 GEPA 变异 |
| Eval dataset | train / val / holdout JSONL | 每条含 `task_input` + `expected_behavior` rubric |
| Session traces | Claude Code history / Copilot events / Hermes sessions | `--eval-source sessiondb` 时挖掘 |
| 约束 | baseline body | size ≤15KB, growth ≤阈值, frontmatter 完整 |
| 可选 | pytest 全量 | `--run-tests` 时作为硬门禁 |

Session 数据来源（`evolution/core/external_importers.py`）：

| 来源 | 路径 |
|------|------|
| Claude Code | `~/.claude/history.jsonl` |
| GitHub Copilot | `~/.copilot/session-state/*/events.jsonl` |
| Hermes Agent | `~/.hermes/sessions/*.json` |

### 4.5 约束门禁

| 门禁 | 规则 |
|------|------|
| 大小限制 | Skill ≤15KB |
| 增长限制 | 相对 baseline 不超过 `max_prompt_growth` |
| 结构 | 有效 YAML frontmatter（name + description） |
| 语义保持 | prompt 约束 + baseline 对比 |
| 测试 | 可选 `pytest tests/ -q` 100% 通过 |
| 发布 | PR 人工 review，不直接 commit |

### 4.6 输出格式

不是 `{action, skill_name, content}` JSON，而是 evolved body + `reassemble_skill(frontmatter, evolved_body)` 保留原 frontmatter。

---

## 5. Evolution Plugin 对照

Evolution Plugin 将 Hermes 能力 **拆成 hook 自动化 reflect + 简化 evolve**。详见 [ARCHITECTURE.md](./ARCHITECTURE.md)。

### 5.1 何时创建/更新 Skill

| 触发 | 条件 | 模式 | 代码入口 |
|------|------|------|---------|
| **增量 reflect** | `tool_count % 15 == 0` | incremental | `hook post-tool-batch` → 后台 `reflect` |
| **会话归档 reflect** | SessionEnd + `reflect_on_session_end=true` | archive | `hook session-end` |
| **手动 reflect** | CLI | incremental / archive | `evolution reflect` |
| **离线 evolve** | CLI / `/evolution:evolve` | 多轮迭代 | `evolution evolve --skill X --iterations N` |

### 5.2 Prompt 模板

| 模板 | 用途 | 关键变量 |
|------|------|----------|
| `reflect-incremental.md` | 增量回顾 | `TracesJSON`, `SkillNames` |
| `reflect-archive.md` | 会话归档 | `TracesJSON` |
| `evolve-skill.md` | 离线进化 | `SkillName`, `Content`, `Iteration`, `TracesJSON` |

**reflect-incremental 期望输出：**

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

**evolve-skill 期望输出：**

```json
{"content":"<full improved SKILL.md>"}
```

模板文件位置：`evolution-plugin/prompts/`

### 5.3 Phase 1 实际入库数据

| 字段 | Hook 提供 | Phase 1 入库 | reflect 可见 |
|------|-----------|-------------|-------------|
| `session_id` | ✅ | ✅ | ✅ |
| `tool_name` + input/output 摘要（≤500 字符） | ✅ | ✅ | ✅ |
| `transcript_path` | ✅ | ❌ | ❌ |
| 用户 prompt / 任务描述 | ✅（在 transcript 中） | ❌ | ❌ |
| `sessions.summary` | SessionEnd | ✅ | archive 路径也未对齐使用 |
| `skill_used` | schema 有 | ❌ 未填 | ❌ |

Trace 结构（`internal/store/models.go`）：

```go
type Trace struct {
    SessionID, Turn, ToolName string
    InputSummary, OutputSummary string
    Success bool
    SkillUsed string  // 未使用
}
```

**影响：** reflect 只能从 tool 序列反推意图，无法做 Hermes 原版的「任务是否完成 / 是否可复用」精确判断。

### 5.4 写入规则

| 场景 | 行为 |
|------|------|
| 路径不存在 | ✅ 创建，自动补 `evolution_version: 1` |
| 已有且含 `evolution_version` | ✅ snapshot → 覆盖 |
| 用户自建 skill（无 `evolution_version`） | ❌ 拒绝（除非 `--force` 或 config） |
| 自动 hook reflect | 永远不带 `--force` |

与 Hermes 对比：Hermes 用 `created_by: agent` 标记；Evolution 用 `evolution_version` 标记，语义类似。

### 5.5 与 Hermes GEPA 的差距

| 能力 | Hermes GEPA | Evolution `evolve` |
|------|-------------|-------------------|
| Eval dataset | train/val/holdout + rubric | ❌ 无，只用 traces |
| 变异策略 | GEPA 定向搜索 + Pareto | 简单 LLM 迭代取 last best |
| 约束门禁 | size/growth/structure/pytest | 仅 Writer 校验 size/frontmatter |
| holdout 评分 | baseline vs evolved 数值对比 | ❌ |
| 输出 | PR 人工 review | 直接写 `.claude/skills/` |

---

## 6. 决策模型：理想 vs Phase 1 现状

**Hermes 理想模型（任务驱动）：**

```mermaid
flowchart TD
    Task[用户任务 / prompt] --> Intent[任务意图与目标]
    Intent --> Eval{tool 序列是否完成该任务?}
    Traces[tool traces] --> Eval
    Eval -->|可复用 workflow| Create[创建 skill]
    Eval -->|已有 skill 可改进| Patch[更新 skill]
    Eval -->|一次性 / 无模式| Skip[skip]
```

**Evolution Plugin Phase 1（机械阈值 + 纯 tool 序列）：**

```mermaid
flowchart TD
    TC[每 N 次 tool call] --> Reflect[claude -p reflect-incremental]
    TR[最近 N 条 trace JSON] --> Reflect
    SN[已有 skill 名列表] --> Reflect
    Reflect -->|JSON action| Write[skill.Writer.Apply]
    Note[缺 user prompt / task boundary]
```

---

## 7. 落地建议优先级

| 优先级 | 内容 | 对齐 Hermes 哪条链路 |
|--------|------|---------------------|
| **P0** | 任务上下文：采集 user prompt / transcript，traces 增加 `user_prompt` / `task_summary` | 链路 A 决策质量 | → [实现方案](./plans/2026-06-22-p0-task-context-collection.md) |
| **P1** | reflect prompt 增加 create/patch 条件（5+ calls、失败→修复、重复模式），传入 skill 摘要 | 链路 A tool description |
| **P2** | evolve eval gate：synthetic eval cases + holdout 分数 ≥ baseline 才采纳 | 链路 C GEPA |
| **P3** | Curator：合并重复 skill、archive 长期未用 | 链路 B |
| **P4** | 运行时 skill 写入等价物（主 Agent 会话内主动写 skill） | 链路 A 原生形态 |

P0 详细方向见 [plans/2026-06-22-p0-task-context-collection.md](./plans/2026-06-22-p0-task-context-collection.md)（UserPromptSubmit + trace 关联 + reflect prompt 升级）。

---

## 8. 快速参考

| 场景 | 触发 | Prompt 形态 | 必需输入 | 期望输出 |
|------|------|------------|---------|---------|
| Hermes 运行时 create | 主 Agent 推理 | `skill_manage` tool description | 会话上下文、skills 索引、用户确认 | tool call → 写 SKILL.md |
| Hermes Curator merge | 空闲 + 7d + consolidate | `CURATOR_REVIEW_PROMPT` + candidate list | agent_created_report、skill 全文 | patch/create/delete + YAML 摘要 |
| Hermes GEPA evolve | CLI | DSPy Signature + GEPA 内部 reflection | skill body、eval dataset、traces | evolved body + metrics.json |
| Evolution reflect | 每 15 tool calls | `reflect-incremental.md` | 15 条 trace JSON、skill 名列表 | `{action, skill_name, content}` |
| Evolution evolve | CLI | `evolve-skill.md` | skill 全文、30 条 traces、iteration | `{content}` |

---

## 9. 相关文档与源码

### 本仓库

- [ARCHITECTURE.md](./ARCHITECTURE.md) — Evolution Plugin 架构与流程
- [plans/2026-06-21-evolution-plugin-design.md](./plans/2026-06-21-evolution-plugin-design.md) — 原始设计 spec
- `evolution-plugin/prompts/` — reflect / evolve 模板

### Hermes 上游

| 仓库 | 关键路径 |
|------|----------|
| [hermes-agent](https://github.com/NousResearch/hermes-agent) | `tools/skill_manager_tool.py`, `tools/skill_usage.py`, `agent/curator.py` |
| [hermes-agent-self-evolution](https://github.com/NousResearch/hermes-agent-self-evolution) | `evolution/skills/evolve_skill.py`, `evolution/core/dataset_builder.py`, `evolution/core/constraints.py` |
| Hermes 文档 | [Prompt Assembly](https://github.com/NousResearch/hermes-agent/blob/main/website/docs/developer-guide/prompt-assembly.md) |
