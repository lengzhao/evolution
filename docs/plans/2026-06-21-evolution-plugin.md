# Evolution Plugin Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Build a Claude Code plugin that gives agents Hermes-style self-evolution for Skills — runtime trace collection, incremental learning, and offline skill optimization.

**Architecture:** Go CLI (`evolution`) handles trace storage (SQLite), skill versioning, and orchestrates `claude -p` for LLM-driven reflect/evolve. Plugin hooks (PostToolBatch, SessionEnd) pipe events to the CLI. Skills land in `.claude/skills/agent_created/` with snapshot-based rollback.

**Tech Stack:** Go 1.22+, SQLite (modernc.org/sqlite), Claude Code Plugin (hooks, skills, bin/), `claude` CLI for `-p` prompts.

**Design doc:** [2026-06-21-evolution-plugin-design.md](./2026-06-21-evolution-plugin-design.md)

---

## Task 1: Project Scaffold

**Files:**
- Create: `go.mod`
- Create: `cmd/evolution/main.go`
- Create: `Makefile`
- Create: `.gitignore`

**Step 1: Initialize Go module**

```bash
cd /Users/qing/code/evolution
go mod init github.com/qing/evolution
```

**Step 2: Create minimal CLI entrypoint**

```go
// cmd/evolution/main.go
package main

import (
    "fmt"
    "os"
    "github.com/qing/evolution/internal/cli"
)

func main() {
    if err := cli.Execute(); err != nil {
        fmt.Fprintf(os.Stderr, "error: %v\n", err)
        os.Exit(1)
    }
}
```

**Step 3: Create Makefile with build targets**

```makefile
.PHONY: build test
BINARY := evolution-plugin/bin/evolution

build:
	GOOS=$(or $(GOOS),$(shell go env GOOS)) \
	GOARCH=$(or $(GOARCH),$(shell go env GOARCH)) \
	go build -o $(BINARY) ./cmd/evolution

test:
	go test ./...
```

**Step 4: Verify build**

Run: `make build`  
Expected: `evolution-plugin/bin/evolution` exists and `./evolution-plugin/bin/evolution --help` prints usage.

---

## Task 2: CLI Framework (cobra)

**Files:**
- Create: `internal/cli/root.go`
- Create: `internal/cli/trace.go`
- Create: `internal/cli/reflect.go`
- Create: `internal/cli/skill.go`
- Create: `internal/cli/evolve.go`
- Modify: `go.mod` (add cobra)

**Step 1: Write failing test for root command**

```go
// internal/cli/root_test.go
func TestRootHelp(t *testing.T) {
    cmd := NewRootCmd()
    cmd.SetArgs([]string{"--help"})
    err := cmd.Execute()
    if err != nil {
        t.Fatalf("help failed: %v", err)
    }
}
```

**Step 2: Run test**

Run: `go test ./internal/cli/... -v -run TestRootHelp`  
Expected: PASS (or FAIL if not implemented — then implement)

**Step 3: Implement cobra root + subcommands stub**

Subcommands: `trace`, `reflect`, `archive`, `skill`, `snapshot`, `rollback`, `list`, `evolve`, `prompt`, `init`

**Step 4: Run all CLI tests**

Run: `go test ./internal/cli/... -v`  
Expected: PASS

---

## Task 3: SQLite Trace Storage

**Files:**
- Create: `internal/store/schema.sql`
- Create: `internal/store/store.go`
- Create: `internal/store/store_test.go`
- Create: `internal/store/models.go`

**Step 1: Write failing test for trace ingest**

```go
func TestIngestTrace(t *testing.T) {
    s := openTestDB(t)
    err := s.IngestTrace(context.Background(), Trace{
        SessionID: "sess-1",
        ToolName:  "Bash",
        Success:   true,
    })
    if err != nil {
        t.Fatal(err)
    }
    count, _ := s.SessionToolCount(context.Background(), "sess-1")
    if count != 1 {
        t.Fatalf("expected 1, got %d", count)
    }
}
```

**Step 2: Run test — expect FAIL**

Run: `go test ./internal/store/... -v -run TestIngestTrace`

**Step 3: Implement schema + IngestTrace + SessionToolCount**

**Step 4: Run test — expect PASS**

---

## Task 4: Trace Ingest from Hook stdin

**Files:**
- Modify: `internal/cli/trace.go`
- Create: `internal/hook/event.go`
- Create: `internal/hook/event_test.go`

**Step 1: Write test parsing PostToolBatch JSON**

Sample hook event JSON from Claude Code docs — parse tool_name, session_id, success.

**Step 2: Implement `evolution trace ingest --event PostToolBatch --stdin`**

**Step 3: Integration test with fixture JSON file**

Run: `cat testdata/post_tool_batch.json | ./evolution-plugin/bin/evolution trace ingest --event PostToolBatch --stdin`  
Expected: exit 0, trace in DB

---

## Task 5: Config & Init

**Files:**
- Create: `internal/config/config.go`
- Create: `internal/config/config_test.go`
- Modify: `internal/cli/init.go`

**Step 1: Test config defaults**

- `tool_call_threshold`: 15
- `skills_dir`: `.claude/skills/agent_created`
- `db_path`: `.claude/evolution/traces.db`

**Step 2: Implement `evolution init`**

Creates:
- `.claude/evolution/`
- `.claude/skills/agent_created/`
- empty DB with schema

Run: `evolution init` in temp dir — verify directories exist.

---

## Task 6: Skill Writer + Snapshot

**Files:**
- Create: `internal/skill/writer.go`
- Create: `internal/skill/writer_test.go`
- Create: `internal/skill/validator.go`

**Step 1: Test write skill with snapshot**

```go
func TestApplyCreatesSnapshot(t *testing.T) {
    w := NewWriter(cfg)
    err := w.Apply("my-skill", skillContent)
    // verify agent_created/my-skill/SKILL.md exists
    // verify history/my-skill/<ts>.md exists
}
```

**Step 2: Implement validator**

- Max 15KB
- Valid frontmatter
- Path must be under `agent_created/`

**Step 3: Implement rollback**

`evolution rollback --skill my-skill` restores previous history entry.

---

## Task 7: Prompt Templates

**Files:**
- Create: `evolution-plugin/prompts/reflect-incremental.md`
- Create: `evolution-plugin/prompts/reflect-archive.md`
- Create: `evolution-plugin/prompts/create-skill.md`
- Create: `evolution-plugin/prompts/evolve-skill.md`
- Create: `internal/prompt/render.go`

**Step 1: Implement `evolution prompt render reflect-incremental --traces-last 15`**

Renders template with:
- Recent traces as JSON
- Existing agent_created skills list
- Instructions to output structured JSON: `{ "action": "create|patch|skip", "skill_name": "...", "content": "..." }`

**Step 2: Test render output contains trace data**

---

## Task 8: Reflect (Runtime Learning)

**Files:**
- Modify: `internal/cli/reflect.go`
- Create: `internal/reflect/runner.go`
- Create: `internal/reflect/runner_test.go`

**Step 1: Test threshold check**

When tool_count=14, `--check-threshold` exits 0 without calling claude.  
When tool_count=15, triggers reflect.

**Step 2: Implement reflect runner**

```go
func (r *Runner) RunIncremental(ctx context.Context) error {
    if !r.shouldReflect() { return nil }
    prompt := r.renderPrompt()
    out, err := r.claude.Run(ctx, prompt) // exec claude -p
    return r.applyOutput(out)
}
```

**Step 3: Mock claude subprocess in test**

**Step 4: Add `--dry-run` flag** — print prompt + parsed output, don't write.

---

## Task 9: Archive (SessionEnd)

**Files:**
- Modify: `internal/cli/archive.go`
- Create: `internal/archive/archive.go`

**Step 1: Test session archive writes summary to sessions table**

**Step 2: Implement `evolution archive`**

Uses `reflect-archive.md` template — lightweight, no mandatory skill write.

---

## Task 10: Plugin Manifest & Hooks

**Files:**
- Create: `evolution-plugin/.claude-plugin/plugin.json`
- Create: `evolution-plugin/hooks/hooks.json`
- Create: `evolution-plugin/settings.json`

**Step 1: Create plugin.json**

```json
{
  "name": "evolution",
  "description": "Self-evolving skills for Claude Code — Hermes-style runtime learning",
  "version": "0.1.0"
}
```

**Step 2: Create hooks.json** (see design doc appendix)

**Step 3: Validate plugin**

Run: `claude plugin validate ./evolution-plugin`  
Expected: no errors

---

## Task 11: Plugin Skills

**Files:**
- Create: `evolution-plugin/skills/curator/SKILL.md`
- Create: `evolution-plugin/skills/evolve/SKILL.md`

**Step 1: curator skill**

Teaches Claude:
- Skills in `agent_created/` are auto-generated
- How to invoke `evolution list`, `evolution rollback`
- When to suggest manual cleanup

**Step 2: evolve skill**

```
/evolution:evolve --skill <name> [--iterations 5]
```

Runs `evolution evolve` with user-provided args.

---

## Task 12: Offline Evolve (Phase 1 basic)

**Files:**
- Modify: `internal/cli/evolve.go`
- Create: `internal/evolve/runner.go`

**Step 1: Test evolve with mocked claude — 2 iterations, picks best by size+format gate**

**Step 2: Implement single-pass evolve (MVP: 1 iteration, extend to N in loop)**

Run: `evolution evolve --skill test-skill --iterations 3 --dry-run`

---

## Task 13: End-to-End Manual Test

**Step 1: Build plugin**

```bash
make build
claude --plugin-dir ./evolution-plugin
```

**Step 2: Init project**

In test project: `evolution init`

**Step 3: Simulate traces**

Pipe fixture events through trace ingest 15 times.

**Step 4: Trigger reflect**

Run: `evolution reflect --mode incremental`  
Verify skill appears in `.claude/skills/agent_created/`.

**Step 5: Test rollback**

Run: `evolution rollback --skill <name>`  
Verify previous content restored.

---

## Task 14: README

**Files:**
- Create: `README.md`

Contents: install, config, CLI reference, architecture link, troubleshooting.

---

## Execution Order

```
Task 1 → 2 → 3 → 4 → 5 → 6 → 7 → 8 → 9 → 10 → 11 → 12 → 13 → 14
```

Tasks 6 and 7 can parallelize after Task 5.  
Task 12 can defer if MVP scope is runtime-only.

---

## Verification Checklist

- [ ] `make build` produces `evolution-plugin/bin/evolution`
- [ ] `go test ./...` passes
- [ ] `claude plugin validate ./evolution-plugin` passes
- [ ] 15 synthetic traces trigger reflect
- [ ] Skill written to `agent_created/` with history snapshot
- [ ] `evolution rollback` restores previous version
- [ ] `--dry-run` never writes files
