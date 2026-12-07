package protocol

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"agy-byom/internal/config"
)

func TestTrimGeminiContextDeepClonesAndPreservesWireMetadata(t *testing.T) {
	var req GeminiRequest
	raw := `{"systemInstruction":{"parts":[{"text":"system","unknown":true}]},"contents":[{"role":"user","parts":[{"text":"hello","unknown":true},{"functionResponse":{"name":"read","response":{"nested":{"value":"original"}},"parts":[{"text":"nested"}]}}]}],"tools":[{"functionDeclarations":[{"name":"read","parameters":{"type":"object"}}]}],"toolConfig":{"functionCallingConfig":{"allowedFunctionNames":["read"]}},"generationConfig":{"stopSequences":["stop"]},"safetySettings":[{"category":"original"}]}`
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatal(err)
	}
	clone, trimmed, err := TrimGeminiContext(&req, config.ModelConfig{})
	if err != nil || trimmed || clone == nil {
		t.Fatalf("clone=%#v trimmed=%t err=%v", clone, trimmed, err)
	}
	if !clone.Contents[0].nonPlainTextJSON || !clone.SystemInstruction.nonPlainTextJSON {
		t.Fatal("clone lost non-plain wire metadata")
	}
	clone.Contents[0].Parts[0].Text = "changed"
	clone.Contents[0].Parts[1].FunctionResponse.Response["nested"].(map[string]any)["value"] = "changed"
	clone.Contents[0].Parts[1].FunctionResponse.Parts[0].Text = "changed"
	clone.SystemInstruction.Parts[0].Text = "changed"
	clone.Tools[0].FunctionDeclarations[0].Parameters["type"] = "changed"
	clone.ToolConfig.FunctionCallingConfig.AllowedFunctionNames[0] = "changed"
	clone.GenerationConfig.StopSequences[0] = "changed"
	clone.SafetySettings[0][0] = 'x'
	if req.Contents[0].Parts[0].Text != "hello" || req.SystemInstruction.Parts[0].Text != "system" ||
		req.Contents[0].Parts[1].FunctionResponse.Response["nested"].(map[string]any)["value"] != "original" ||
		req.Contents[0].Parts[1].FunctionResponse.Parts[0].Text != "nested" ||
		req.Tools[0].FunctionDeclarations[0].Parameters["type"] != "object" ||
		req.ToolConfig.FunctionCallingConfig.AllowedFunctionNames[0] != "read" ||
		req.GenerationConfig.StopSequences[0] != "stop" || req.SafetySettings[0][0] != '{' {
		t.Fatal("modifying cloned request mutated input")
	}
}

func TestTrimGeminiContextPreservesOpeningAndAtomicToolPairs(t *testing.T) {
	text := func(role, body string) GeminiContent {
		return GeminiContent{Role: role, Parts: []GeminiPart{{Text: body}}}
	}
	req := &GeminiRequest{Contents: []GeminiContent{
		text("user", "opening:"+strings.Repeat("o", 800)),
		text("model", "stale:"+strings.Repeat("s", 12000)),
		{Role: "model", Parts: []GeminiPart{{FunctionCall: &GeminiFunctionCall{ID: "call", Name: "read", Args: map[string]any{"path": "file"}}}}},
		{Role: "user", Parts: []GeminiPart{{FunctionResponse: &GeminiFunctionResponse{ID: "call", Name: "read", Response: map[string]any{"output": strings.Repeat("r", 4000)}}}}},
		text("user", "latest:"+strings.Repeat("l", 2400)),
	}}
	for _, tc := range []struct {
		window   int
		wantPair bool
	}{
		{6000, true},
		{2500, false},
	} {
		got, trimmed, err := TrimGeminiContext(req, config.ModelConfig{ContextWindow: tc.window, DefaultMaxOut: 1000, MaxTokens: 1000})
		if err != nil || !trimmed {
			t.Fatalf("window=%d trimmed=%t err=%v", tc.window, trimmed, err)
		}
		var opening, stale, latest, call, response bool
		for _, content := range got.Contents {
			for _, part := range content.Parts {
				opening = opening || strings.HasPrefix(part.Text, "opening:")
				stale = stale || strings.HasPrefix(part.Text, "stale:")
				latest = latest || strings.HasPrefix(part.Text, "latest:")
				call = call || part.FunctionCall != nil
				response = response || part.FunctionResponse != nil
			}
		}
		if !opening || stale || !latest || call != tc.wantPair || response != tc.wantPair {
			t.Fatalf("window=%d opening=%t stale=%t latest=%t call=%t response=%t", tc.window, opening, stale, latest, call, response)
		}
	}
	if len(req.Contents) != 5 || !strings.HasPrefix(req.Contents[1].Parts[0].Text, "stale:") {
		t.Fatal("trimming mutated input history")
	}
}

func TestTrimGeminiContextSmallWindowHeadroom(t *testing.T) {
	model := config.ModelConfig{ContextWindow: 8192, DefaultMaxOut: 8192, MaxTokens: 16384}
	makeText := func(n int) GeminiContent {
		return GeminiContent{Role: "user", Parts: []GeminiPart{{Text: strings.Repeat("a", n*4)}}}
	}
	for _, tc := range []struct {
		name              string
		contents          []GeminiContent
		wantTrim, wantErr bool
	}{
		{"one turn fits hard budget", []GeminiContent{makeText(6000)}, false, false},
		{"one turn exceeds hard budget", []GeminiContent{makeText(7500)}, false, true},
		{"opening dropped last", []GeminiContent{makeText(1000), makeText(5000)}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := &GeminiRequest{Contents: tc.contents}
			got, trimmed, err := TrimGeminiContext(req, model)
			if errors.Is(err, ErrContextBudgetExceeded) != tc.wantErr || trimmed != tc.wantTrim {
				t.Fatalf("trimmed=%t err=%v", trimmed, err)
			}
			if !tc.wantErr && (got == nil || len(got.Contents) != 1 || len(got.Contents[0].Parts[0].Text) != len(tc.contents[len(tc.contents)-1].Parts[0].Text)) {
				t.Fatal("newest turn not preserved")
			}
		})
	}
}

func TestTrimGeminiContextIncludesToolsAndImages(t *testing.T) {
	model := config.ModelConfig{ContextWindow: 2000, DefaultMaxOut: 500, MaxTokens: 500}
	image := GeminiPart{InlineData: &GeminiInlineData{MimeType: "image/png", Data: "not-counted-as-text"}}
	tools := []GeminiTool{{FunctionDeclarations: []GeminiFunctionDeclaration{{Name: "read", Description: strings.Repeat("x", 2000)}}}}
	for _, tc := range []struct {
		name                          string
		withImage, withTools, wantErr bool
	}{
		{"only image", true, false, false}, {"only tools", false, true, false}, {"both", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := &GeminiRequest{Contents: []GeminiContent{{Role: "user", Parts: []GeminiPart{{Text: "latest"}}}}}
			if tc.withImage {
				req.Contents[0].Parts = append(req.Contents[0].Parts, image)
			}
			if tc.withTools {
				req.Tools = tools
			}
			_, _, err := TrimGeminiContext(req, model)
			if errors.Is(err, ErrContextBudgetExceeded) != tc.wantErr {
				t.Fatalf("err=%v", err)
			}
		})
	}
}
