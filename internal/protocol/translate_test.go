package protocol

import (
	"encoding/json"
	"strings"
	"testing"

	"agy-byom/internal/config"
)

func TestGeminiToAnthropicRequestTranslation(t *testing.T) {
	model := config.ModelConfig{
		ID:            "MiniMax-M3.1-Flash",
		SupportsTools: true,
		Reasoning:     true,
		MaxTokens:     512000,
		DefaultMaxOut: 32768,
		Thinking: config.ThinkingConfig{
			Mode:         "anthropic-adaptive",
			Efforts:      []string{"minimal", "low", "medium", "high", "xhigh", "max"},
			DefaultLevel: "high",
		},
	}

	req := &GeminiRequest{
		SystemInstruction: &GeminiContent{
			Parts: []GeminiPart{{Text: "You are a helpful engineer."}},
		},
		Tools: []GeminiTool{{
			FunctionDeclarations: []GeminiFunctionDeclaration{{
				Name:        "read_file",
				Description: "Read a file",
				Parameters: map[string]any{
					"type": "OBJECT",
					"properties": map[string]any{
						"path": map[string]any{"type": "STRING"},
					},
					"required": []any{"path"},
				},
			}},
		}},
		Contents: []GeminiContent{
			{Role: "user", Parts: []GeminiPart{{Text: "Read main.go"}}},
			{Role: "model", Parts: []GeminiPart{
				{Text: "Let me check", Thought: true, ThoughtSignature: "sig_abc"},
				{FunctionCall: &GeminiFunctionCall{Name: "read_file", Args: map[string]any{"path": "main.go"}}},
			}},
			{Role: "user", Parts: []GeminiPart{
				{FunctionResponse: &GeminiFunctionResponse{Name: "read_file", Response: map[string]any{"output": "package main"}}},
			}},
		},
		GenerationConfig: &GeminiGenConfig{
			ThinkingConfig: &GeminiThinkingConfig{ThinkingLevel: "LOW"},
		},
	}

	out, err := GeminiToAnthropic(req, TranslateOptions{
		Model:       model,
		Stream:      true,
		PromptCache: true,
	})
	if err != nil {
		t.Fatalf("GeminiToAnthropic error: %v", err)
	}
	if out.Model != "MiniMax-M3.1-Flash" {
		t.Fatalf("unexpected model %q", out.Model)
	}
	if len(out.System) != 1 || out.System[0].CacheControl == nil {
		t.Fatalf("expected system block with cache_control")
	}
	if len(out.Tools) != 1 || out.Tools[0].InputSchema["type"] != "object" {
		t.Fatalf("expected normalized lowercase schema, got %+v", out.Tools)
	}
	if out.Thinking == nil || out.Thinking.Type != "adaptive" || out.OutputConfig == nil || out.OutputConfig.Effort != "low" {
		t.Fatalf("unexpected thinking config: %+v / %+v", out.Thinking, out.OutputConfig)
	}
	// Verify correlated tool_use ID and tool_result ID
	toolUseID := out.Messages[1].Content[1].ID
	toolResID := out.Messages[2].Content[0].ToolUseID
	if toolUseID == "" || toolUseID != toolResID {
		t.Fatalf("tool IDs did not correlate: %q vs %q", toolUseID, toolResID)
	}
	// Verify dual-breakpoint sliding cache on both user turns
	if out.Messages[0].Content[0].CacheControl == nil || out.Messages[2].Content[0].CacheControl == nil {
		t.Fatalf("expected dual-breakpoint cache_control on last 2 user messages")
	}

	// Verify SkipCache omits all cache_control markers (background guard)
	bgOut, err := GeminiToAnthropic(req, TranslateOptions{
		Model:          model,
		Stream:         false,
		PromptCache:    true,
		SkipCache:      true,
		EffortOverride: "minimal",
	})
	if err != nil {
		t.Fatalf("SkipCache translate: %v", err)
	}
	if bgOut.System[0].CacheControl != nil || bgOut.Messages[2].Content[0].CacheControl != nil {
		t.Fatalf("expected SkipCache to omit all cache_control breakpoints")
	}
}

func TestStreamAnthropicToGemini(t *testing.T) {
	sse := strings.Join([]string{
		`event: message_start`,
		`data: {"type":"message_start","message":{"id":"msg_123","usage":{"input_tokens":100,"cache_read_input_tokens":80}}}`,
		``,
		`event: content_block_start`,
		`data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking"}}`,
		``,
		`event: content_block_delta`,
		`data: {"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Step 1"}}`,
		``,
		`event: content_block_start`,
		`data: {"type":"content_block_start","index":1,"content_block":{"type":"text"}}`,
		``,
		`event: content_block_delta`,
		`data: {"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Hello world"}}`,
		``,
		`event: content_block_start`,
		`data: {"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"toolu_1","name":"ls"}}`,
		``,
		`event: content_block_delta`,
		`data: {"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"path\":\"/tmp\"}"}}`,
		``,
		`event: content_block_stop`,
		`data: {"type":"content_block_stop","index":2}`,
		``,
		`event: message_delta`,
		`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":42}}`,
		``,
		`event: message_stop`,
		`data: {"type":"message_stop"}`,
		``,
	}, "\n")

	var chunks []*GeminiResponse
	usage, err := StreamAnthropicToGemini(strings.NewReader(sse), "minimax/MiniMax-M3.1-Flash", func(c *GeminiResponse) error {
		chunks = append(chunks, c)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamAnthropicToGemini: %v", err)
	}
	if len(chunks) != 4 {
		t.Fatalf("expected 4 gemini chunks (thought, text, tool_call, stop), got %d", len(chunks))
	}
	if !chunks[0].Candidates[0].Content.Parts[0].Thought {
		t.Fatalf("expected first chunk to be thought")
	}
	if chunks[1].Candidates[0].Content.Parts[0].Text != "Hello world" {
		t.Fatalf("unexpected text chunk")
	}
	fc := chunks[2].Candidates[0].Content.Parts[0].FunctionCall
	if fc == nil || fc.Name != "ls" || fc.Args["path"] != "/tmp" {
		t.Fatalf("unexpected tool call chunk: %+v", fc)
	}
	if usage.CacheReadTokens != 80 || usage.OutputTokens != 42 {
		t.Fatalf("unexpected usage: %+v", usage)
	}
	final := chunks[3]
	if final.UsageMetadata == nil || final.UsageMetadata.CachedContentTokenCount != 80 {
		t.Fatalf("expected cached token count in final chunk: %+v", final.UsageMetadata)
	}
}

func TestDecodeToolArgs(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want map[string]any
	}{
		{"null literal", "null", map[string]any{}},
		{"null padded", "  null\n", map[string]any{}},
		{"empty", "", map[string]any{}},
		{"malformed", "{not json", map[string]any{}},
		{"object", `{"Path":"/tmp"}`, map[string]any{"Path": "/tmp"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := decodeToolArgs(tc.raw)
			if got == nil {
				t.Fatalf("decodeToolArgs(%q) returned nil; must be a non-nil object", tc.raw)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("decodeToolArgs(%q) = %+v, want %+v", tc.raw, got, tc.want)
			}
			for k, v := range tc.want {
				if got[k] != v {
					t.Fatalf("decodeToolArgs(%q)[%q] = %v, want %v", tc.raw, k, got[k], v)
				}
			}
		})
	}
}

func TestStreamAnthropicToGeminiNullToolArgs(t *testing.T) {
	sse := strings.Join([]string{
		`data: {"type":"message_start","message":{"id":"msg_n","usage":{"input_tokens":10}}}`,
		``,
		`data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_n","name":"read_file"}}`,
		``,
		`data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"null"}}`,
		``,
		`data: {"type":"content_block_stop","index":0}`,
		``,
		`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":5}}`,
		``,
		`data: {"type":"message_stop"}`,
		``,
	}, "\n")
	var chunks []*GeminiResponse
	if _, err := StreamAnthropicToGemini(strings.NewReader(sse), "qwen/qwen4-max", func(c *GeminiResponse) error {
		chunks = append(chunks, c)
		return nil
	}); err != nil {
		t.Fatalf("StreamAnthropicToGemini: %v", err)
	}
	var fc *GeminiFunctionCall
	for _, c := range chunks {
		for _, p := range c.Candidates[0].Content.Parts {
			if p.FunctionCall != nil {
				fc = p.FunctionCall
			}
		}
	}
	if fc == nil {
		t.Fatal("expected a tool call chunk")
	}
	if fc.Args == nil {
		t.Fatal("tool args must be a JSON object, got nil (serializes as null)")
	}
	b, err := json.Marshal(fc)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(b), `"args":null`) {
		t.Fatalf("args serialized as null: %s", b)
	}
}
