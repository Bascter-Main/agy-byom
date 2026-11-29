package protocol

import (
	"strings"
	"testing"

	"agy-byom/internal/config"
)

func TestGeminiToOpenAIRequestAndStream(t *testing.T) {
	model := config.ModelConfig{
		ID:            "gpt-5-mini",
		SupportsTools: true,
		Reasoning:     true,
		MaxTokens:     65536,
		DefaultMaxOut: 16384,
		Thinking:      config.ThinkingConfig{Mode: "anthropic-adaptive", DefaultLevel: "high"},
	}

	req := &GeminiRequest{
		SystemInstruction: &GeminiContent{Parts: []GeminiPart{{Text: "Be concise."}}},
		Tools: []GeminiTool{{
			FunctionDeclarations: []GeminiFunctionDeclaration{{
				Name:       "read_file",
				Parameters: map[string]any{"type": "OBJECT", "properties": map[string]any{"path": map[string]any{"type": "STRING"}}},
			}},
		}},
		Contents: []GeminiContent{
			{Role: "user", Parts: []GeminiPart{{Text: "Check main.go"}}},
		},
	}

	oReq, err := GeminiToOpenAI(req, TranslateOptions{Model: model, Stream: true})
	if err != nil {
		t.Fatalf("GeminiToOpenAI: %v", err)
	}
	if oReq.Model != "gpt-5-mini" || len(oReq.Messages) != 2 || len(oReq.Tools) != 1 || oReq.ReasoningEffort != "high" {
		t.Fatalf("unexpected openai request: %+v", oReq)
	}

	sse := strings.Join([]string{
		`data: {"id":"chatcmpl_1","choices":[{"index":0,"delta":{"reasoning_content":"Thinking..."}}]}`,
		`data: {"id":"chatcmpl_1","choices":[{"index":0,"delta":{"content":"Done"}}]}`,
		`data: {"id":"chatcmpl_1","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"read_file","arguments":"{\"path\":"}}]}}]}`,
		`data: {"id":"chatcmpl_1","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"main.go\"}"}}]}}]}`,
		`data: {"id":"chatcmpl_1","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":100,"completion_tokens":25,"prompt_tokens_details":{"cached_tokens":60}}}`,
		`data: [DONE]`,
	}, "\n")

	var chunks []*GeminiResponse
	usage, err := StreamOpenAIToGemini(strings.NewReader(sse), "oai/gpt-5-mini", func(c *GeminiResponse) error {
		chunks = append(chunks, c)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamOpenAIToGemini: %v", err)
	}
	if len(chunks) != 4 {
		t.Fatalf("expected 4 chunks (thought, text, tool_call, stop), got %d", len(chunks))
	}
	fc := chunks[2].Candidates[0].Content.Parts[0].FunctionCall
	if fc == nil || fc.Name != "read_file" || fc.Args["path"] != "main.go" {
		t.Fatalf("unexpected assembled tool call: %+v", fc)
	}
	if usage.CacheReadTokens != 60 || usage.InputTokens != 40 || usage.OutputTokens != 25 {
		t.Fatalf("unexpected usage split: %+v", usage)
	}
}

func TestOpenAISanitizeToolPairsAndNonContiguousIndices(t *testing.T) {
	model := config.ModelConfig{ID: "gpt-5-mini", SupportsTools: true, MaxTokens: 32768}
	req := &GeminiRequest{
		Contents: []GeminiContent{
			{Role: "user", Parts: []GeminiPart{
				{FunctionResponse: &GeminiFunctionResponse{ID: "orphan_call", Name: "read_file", Response: map[string]any{"output": "ok"}}},
				{InlineData: &GeminiInlineData{MimeType: "video/mp4", Data: "AAAA"}},
			}},
		},
	}
	oReq, err := GeminiToOpenAI(req, TranslateOptions{Model: model})
	if err != nil {
		t.Fatalf("GeminiToOpenAI: %v", err)
	}
	for _, m := range oReq.Messages {
		if m.Role == "tool" {
			t.Fatalf("expected orphan tool response to be neutralized to user prose, got %+v", m)
		}
	}
	if len(oReq.Messages) == 0 {
		t.Fatalf("expected video notice + orphan prose messages, got 0")
	}

	// Non-contiguous tool index (e.g. index 5) must still emit tool call
	sse := strings.Join([]string{
		`data: {"id":"c2","choices":[{"index":0,"delta":{"tool_calls":[{"index":5,"id":"call_5","type":"function","function":{"name":"ping","arguments":"{}"}}]}}]}`,
		`data: {"id":"c2","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
		`data: [DONE]`,
	}, "\n")
	var gotTool *GeminiFunctionCall
	_, err = StreamOpenAIToGemini(strings.NewReader(sse), "oai/gpt-5-mini", func(c *GeminiResponse) error {
		for _, cand := range c.Candidates {
			if cand.Content != nil {
				for _, p := range cand.Content.Parts {
					if p.FunctionCall != nil {
						gotTool = p.FunctionCall
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("stream error: %v", err)
	}
	if gotTool == nil || gotTool.Name != "ping" || gotTool.ID != "call_5" {
		t.Fatalf("expected non-contiguous index 5 tool call to be emitted, got %+v", gotTool)
	}
}
