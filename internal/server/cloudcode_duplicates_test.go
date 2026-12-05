package server

import (
	"bytes"
	"fmt"
	"log"
	"strings"
	"testing"

	"agy-byom/internal/config"
	"agy-byom/internal/protocol"
	"agy-byom/internal/router"
)

// Two enabled providers with the same model ID must produce two distinct
// picker entries with distinct wire URLs, and each URL must route back to its
// own provider.
func TestInjectBYOMDuplicateModelIDDisambiguated(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Providers = []config.ProviderConfig{
		{
			ID: "openai", Name: "OpenAI", Enabled: true,
			API: "openai-compatible", BaseURL: "https://api.openai.example.com",
			Models: []config.ModelConfig{{ID: "gpt-5.4", Alias: "gpt-5.4", Name: "GPT 5.4", Enabled: true}},
		},
		{
			ID: "chatgpt-sub", Name: "ChatGPT", Enabled: true,
			API: "openai-responses", BaseURL: "https://chatgpt.example.com", AuthType: "chatgpt-oauth",
			Models: []config.ModelConfig{{ID: "gpt-5.4", Alias: "gpt-5.4", Name: "GPT 5.4 (sub)", Enabled: true}},
		},
	}

	var logBuf bytes.Buffer
	oldOut := log.Writer()
	log.SetOutput(&logBuf)
	defer log.SetOutput(oldOut)

	doc := map[string]any{"models": map[string]any{}}
	InjectBYOMModelsIntoCatalog(doc, cfg)

	models := doc["models"].(map[string]any)
	first, ok := models["byom/gpt-5.4"].(map[string]any)
	if !ok {
		t.Fatalf("first provider entry missing: %+v", models)
	}
	second, ok := models["byom/chatgpt-sub/gpt-5.4"].(map[string]any)
	if !ok {
		t.Fatalf("duplicate entry not disambiguated: %+v", models)
	}
	if first["modelUrl"] != "gemini-api://gpt-5.4" {
		t.Fatalf("first entry wire URL changed: %v", first["modelUrl"])
	}
	if second["modelUrl"] != "gemini-api://chatgpt-sub/gpt-5.4" {
		t.Fatalf("duplicate wire URL not provider-qualified: %v", second["modelUrl"])
	}
	if first["model"] == second["model"] {
		t.Fatalf("both entries share a placeholder slot: %v", first["model"])
	}
	if !strings.Contains(logBuf.String(), "duplicate") {
		t.Fatalf("expected duplicate-ID warning in log, got %q", logBuf.String())
	}

	// Wire URLs must route to their own providers.
	plan, err := router.Resolve(cfg, "gpt-5.4", protocol.RequestSignals{}, nil)
	if err != nil || plan.Primary.Provider.ID != "openai" {
		t.Fatalf("bare ID routing: plan=%+v err=%v", plan, err)
	}
	plan, err = router.Resolve(cfg, "chatgpt-sub/gpt-5.4", protocol.RequestSignals{}, nil)
	if err != nil || plan.Primary.Provider.ID != "chatgpt-sub" {
		t.Fatalf("qualified ID routing: plan=%+v err=%v", plan, err)
	}
}

// Exhausting the 32 MODEL_PLACEHOLDER_M334..M365 slots must log a warning
// instead of silently dropping models.
func TestInjectBYOMSlotCapWarns(t *testing.T) {
	cfg := config.DefaultConfig()
	p := config.ProviderConfig{
		ID: "many", Name: "Many", Enabled: true,
		API: "openai-compatible", BaseURL: "https://many.example.com",
	}
	for i := 0; i < 34; i++ {
		p.Models = append(p.Models, config.ModelConfig{
			ID: fmt.Sprintf("model-%02d", i), Alias: fmt.Sprintf("model-%02d", i), Enabled: true,
		})
	}
	cfg.Providers = []config.ProviderConfig{p}

	var logBuf bytes.Buffer
	oldOut := log.Writer()
	log.SetOutput(&logBuf)
	defer log.SetOutput(oldOut)

	doc := map[string]any{"models": map[string]any{}}
	InjectBYOMModelsIntoCatalog(doc, cfg)

	models := doc["models"].(map[string]any)
	if len(models) != 32 {
		t.Fatalf("expected exactly 32 injected entries, got %d", len(models))
	}
	if !strings.Contains(logBuf.String(), "placeholder slots exhausted") {
		t.Fatalf("expected slot-cap warning, got %q", logBuf.String())
	}
	// The dropped models are the last ones; the first 32 keep their entries.
	if _, ok := models["byom/model-00"]; !ok {
		t.Fatalf("first model lost its entry")
	}
	if _, ok := models["byom/model-33"]; ok {
		t.Fatalf("model beyond the cap unexpectedly present")
	}
}
