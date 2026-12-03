package agent

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

func TestLiveOpenAICompatibleParallelTools(t *testing.T) {
	base, model := os.Getenv("LLM_BASE_URL"), os.Getenv("LLM_MODEL")
	if base == "" || model == "" {
		t.Skip("set LLM_BASE_URL and LLM_MODEL for live OpenAI-compatible provider validation")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	chat, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		BaseURL: base, Model: model, APIKey: os.Getenv("LLM_API_KEY"), Timeout: 40 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	type request struct {
		VersionID int `json:"version_id" jsonschema:"required"`
	}
	type snapshot struct {
		EvidenceID string `json:"evidence_id"`
		Points     int    `json:"points"`
	}
	type specialist struct {
		name, toolName, evidence string
		calls                    atomic.Int32
	}
	specialists := []*specialist{
		{name: "policy", toolName: "read_policy_snapshot", evidence: "policy-limit-47"},
		{name: "risk", toolName: "read_risk_snapshot", evidence: "task-revision-81"},
	}
	var agents []adk.Agent
	for _, specialist := range specialists {
		read, err := utils.InferTool(specialist.toolName, "Read the synthetic evidence for task version 81.",
			func(_ context.Context, input request) (snapshot, error) {
				if input.VersionID != 81 {
					return snapshot{}, fmt.Errorf("unknown version %d", input.VersionID)
				}
				specialist.calls.Add(1)
				return snapshot{EvidenceID: specialist.evidence, Points: 25}, nil
			})
		if err != nil {
			t.Fatal(err)
		}
		reviewer, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
			Name: specialist.name, Description: "Read and cite one independent piece of moderation evidence.",
			Instruction: "Call " + specialist.toolName + " with version_id 81. After receiving the tool result, reply with only its exact evidence_id value.",
			Model:       chat, MaxIterations: 3,
			ToolsConfig: adk.ToolsConfig{ToolsNodeConfig: compose.ToolsNodeConfig{Tools: []tool.BaseTool{read}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		agents = append(agents, reviewer)
	}
	parallel, err := adk.NewParallelAgent(ctx, &adk.ParallelAgentConfig{
		Name: "verification_probe", Description: "Independent policy and risk reviewers.", SubAgents: agents,
	})
	if err != nil {
		t.Fatal(err)
	}
	runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: parallel})
	events := runner.Query(ctx, "Read your assigned evidence for the synthetic task version 81 and return its evidence ID.")
	replies := map[string]string{}
	for {
		event, ok := events.Next()
		if !ok {
			break
		}
		if event.Err != nil {
			t.Fatal(event.Err)
		}
		if event.Output == nil || event.Output.MessageOutput == nil {
			continue
		}
		msg, err := event.Output.MessageOutput.GetMessage()
		if err != nil {
			t.Fatal(err)
		}
		if msg != nil && msg.Role == schema.Assistant && len(msg.ToolCalls) == 0 {
			replies[event.AgentName] = strings.TrimSpace(msg.Content)
		}
	}
	for _, specialist := range specialists {
		if specialist.calls.Load() == 0 || !strings.Contains(replies[specialist.name], specialist.evidence) {
			t.Errorf("%s: tool calls=%d, evidence ID returned=%t",
				specialist.name, specialist.calls.Load(), strings.Contains(replies[specialist.name], specialist.evidence))
		}
	}
}
