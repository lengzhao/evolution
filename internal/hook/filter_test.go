package hook

import (
	"testing"

	"github.com/lengzhao/evolution/internal/store"
)

func TestFilterSelfTraces(t *testing.T) {
	traces := []store.Trace{
		{ToolName: "Bash", InputSummary: `{"command":"evolution reflect --mode incremental"}`},
		{ToolName: "Read", InputSummary: `{"file":"main.go"}`},
	}
	filtered := FilterSelfTraces(traces)
	if len(filtered) != 1 {
		t.Fatalf("expected 1 trace, got %d", len(filtered))
	}
	if filtered[0].ToolName != "Read" {
		t.Fatalf("unexpected trace: %+v", filtered[0])
	}
}

func TestIsSelfReferentialHookCommand(t *testing.T) {
	tr := store.Trace{
		ToolName:     "Bash",
		InputSummary: `{"command":"${CLAUDE_PLUGIN_ROOT}/bin/evolution hook post-tool-batch"}`,
	}
	if !IsSelfReferential(tr) {
		t.Fatal("expected hook command to be self-referential")
	}
}
