package server

import (
	"encoding/json"
	"strings"
	"testing"

	"agy-byom/internal/config"
	"agy-byom/internal/protocol"
	"agy-byom/internal/router"
)

func TestKiroEffortOffDisablesThinking(t *testing.T) {
	target := router.ResolvedTarget{
		Model:          config.ModelConfig{ID: "claude-test"},
		EffortOverride: " OFF ",
	}
	body, thinking, _, _, err := kiroRequestFor(target, &protocol.AnthropicRequest{}, "")
	if err != nil {
		t.Fatalf("kiroRequestFor: %v", err)
	}
	if thinking {
		t.Fatalf("effort=off must disable Kiro thinking; body=%s", body)
	}
}

func TestKiroEffortMinimalDisablesThinking(t *testing.T) {
	target := router.ResolvedTarget{
		Model:          config.ModelConfig{ID: "claude-test"},
		EffortOverride: " Minimal ",
	}
	body, thinking, _, _, err := kiroRequestFor(target, &protocol.AnthropicRequest{}, "")
	if err != nil {
		t.Fatalf("kiroRequestFor: %v", err)
	}
	if thinking {
		t.Fatalf("effort=minimal without explicit thinking must disable Kiro thinking; body=%s", body)
	}
}

func TestKiroEffortTelemetryMatchesEncodedBudget(t *testing.T) {
	for _, tc := range []struct {
		thinking bool
		effort   string
		want     string
	}{
		{false, "max", ""},
		{true, "minimal", "minimal (4000 tokens)"},
		{true, "medium", "medium (20000 tokens)"},
		{true, "max", "max (60000 tokens)"},
	} {
		if got := formatKiroEffort(tc.thinking, tc.effort); got != tc.want {
			t.Errorf("formatKiroEffort(%t, %q) = %q, want %q", tc.thinking, tc.effort, got, tc.want)
		}
	}
}

func TestKiroExplicitThinkingMinimalUsesSmallBudget(t *testing.T) {
	target := router.ResolvedTarget{
		Model:          config.ModelConfig{ID: "claude-test"},
		EffortOverride: " Minimal ",
	}
	req := &protocol.AnthropicRequest{Thinking: &protocol.AnthropicThinking{Type: "enabled"}}
	body, thinking, _, effort, err := kiroRequestFor(target, req, "")
	if err != nil {
		t.Fatalf("kiroRequestFor: %v", err)
	}
	if !thinking {
		t.Fatal("explicitly enabled thinking must remain enabled for effort=minimal")
	}
	if effort != "minimal" || protocol.KiroThinkingBudget(effort) != 4000 {
		t.Fatalf("reported Kiro effort must match encoded budget; effort=%q budget=%d", effort, protocol.KiroThinkingBudget(effort))
	}
	var decoded struct {
		ConversationState struct {
			CurrentMessage struct {
				UserInputMessage struct {
					Content string `json:"content"`
				} `json:"userInputMessage"`
			} `json:"currentMessage"`
		} `json:"conversationState"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode Kiro request: %v", err)
	}
	if !strings.Contains(decoded.ConversationState.CurrentMessage.UserInputMessage.Content, "<max_thinking_length>4000</max_thinking_length>") {
		t.Fatalf("minimal thinking budget marker missing: %q", decoded.ConversationState.CurrentMessage.UserInputMessage.Content)
	}
}
