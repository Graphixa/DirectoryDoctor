package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Graphixa/DirectoryDoctor/internal/config"
	"github.com/Graphixa/DirectoryDoctor/internal/scanner"
)

func TestExtractPlanJSON(t *testing.T) {
	raw, err := extractPlanJSON("```json\n{\"id\":\"p\"}\n```")
	if err != nil || string(raw) != `{"id":"p"}` {
		t.Fatalf("fenced: %q %v", raw, err)
	}
	raw, err = extractPlanJSON("Here you go:\n{\"id\":\"p\"}\n")
	if err != nil || string(raw) != `{"id":"p"}` {
		t.Fatalf("prose: %q %v", raw, err)
	}
	if _, err := extractPlanJSON("no json here"); err == nil {
		t.Fatal("expected error")
	}
}

func TestRedactSecret(t *testing.T) {
	if got := redact("invalid key sk-secret used", "sk-secret"); strings.Contains(got, "sk-secret") {
		t.Fatalf("leaked: %s", got)
	}
}

func TestDummyLLMKey(t *testing.T) {
	if !dummyLLMKey("••••••••••••••••") || dummyLLMKey("sk-live") || dummyLLMKey("") {
		t.Fatal("dummy mask")
	}
}

func TestChatURL(t *testing.T) {
	u, err := chatURL("")
	if err != nil || u != defaultOpenAIBase+"/chat/completions" {
		t.Fatalf("default: %s %v", u, err)
	}
	u, err = chatURL("https://openrouter.ai/api/v1/chat/completions")
	if err != nil || u != "https://openrouter.ai/api/v1/chat/completions" {
		t.Fatalf("trim: %s %v", u, err)
	}
	if _, err := chatURL("javascript:alert(1)"); err == nil {
		t.Fatal("expected reject")
	}
}

func TestModelsURL(t *testing.T) {
	u, err := modelsURL("")
	if err != nil || u != defaultOpenAIBase+"/models" {
		t.Fatalf("default: %s %v", u, err)
	}
	u, err = modelsURL("https://api.groq.com/openai/v1/")
	if err != nil || u != "https://api.groq.com/openai/v1/models" {
		t.Fatalf("trim: %s %v", u, err)
	}
}

func TestResolveBase(t *testing.T) {
	u, err := resolveBase(config.File{LLMProvider: "openai"})
	if err != nil || u != defaultOpenAIBase {
		t.Fatalf("openai: %s %v", u, err)
	}
	u, err = resolveBase(config.File{LLMProvider: "groq"})
	if err != nil || u != "https://api.groq.com/openai/v1" {
		t.Fatalf("groq: %s %v", u, err)
	}
	if _, err := resolveBase(config.File{LLMProvider: "compatible"}); err != errNoLLMBase {
		t.Fatalf("compatible: %v", err)
	}
}

func TestSummarizeSnapshotTruncates(t *testing.T) {
	old := summaryLimit
	summaryLimit = 400
	t.Cleanup(func() { summaryLimit = old })
	nodes := make([]scanner.Node, 0, 40)
	for i := 0; i < 40; i++ {
		kind := "file"
		if i%5 == 0 {
			kind = "folder"
		}
		nodes = append(nodes, scanner.Node{ID: "n" + strings.Repeat("x", 8) + string(rune('a'+i%26)), Name: "item", Kind: kind, Path: "root/item"})
	}
	sum := summarizeSnapshot(&scanner.Snapshot{ID: "scan-1", Nodes: nodes})
	if !sum.Truncated || sum.Included == 0 || sum.Included >= sum.NodeCount {
		t.Fatalf("truncate: %+v", sum)
	}
}

func TestLLMInstructionsMatchDocs(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "LLM_INSTRUCTIONS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), llmInstructions) {
		t.Fatal("llm instructions drifted from docs/LLM_INSTRUCTIONS.md")
	}
}
