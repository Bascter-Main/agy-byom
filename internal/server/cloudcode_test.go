package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"agy-byom/internal/config"
	"agy-byom/internal/telemetry"
)

func TestCloudCodeFetchAvailableModelsInjection(t *testing.T) {
	// Mock Google Cloud Code upstream returning native Gemini models
	mockCC := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1internal:fetchAvailableModels" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-oauth-token" {
			http.Error(w, "missing oauth", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"models": {
				"gemini-4-neon-high": {"model": "MODEL_PLACEHOLDER_M1", "displayName": "Gemini 4 Neon (High)"}
			},
			"groupedModels": {
				"gemini-4-neon": {"displayName": "Gemini 4 Neon", "supportedThinkingLevels": [{"thinkingSuffix": "high", "thinkingDisplayName": "High"}]}
			},
			"agentModelSorts": [
				{"displayName": "Recommended", "groups": [{"displayName": "Models", "modelIds": ["gemini-4-neon-high"]}]}
			]
		}`))
	}))
	defer mockCC.Close()

	dir := t.TempDir()
	store, err := config.NewStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	cfg := store.Get()
	cfg.Providers = []config.ProviderConfig{
		{
			ID:      "minimax",
			Name:    "Minimax",
			Enabled: true,
			API:     "anthropic-messages",
			BaseURL: "https://api.minimax.example.com",
			APIKey:  config.NewSecret("sk-mm"),
			Models: []config.ModelConfig{{
				ID:            "MiniMax-M3.1-Flash",
				Alias:         "minimax-m3.1-flash",
				Name:          "MiniMax M3.1 Flash",
				Enabled:       true,
				Reasoning:     true,
				Inputs:        []string{"text"},
				ContextWindow: 1000000,
				MaxTokens:     512000,
				Thinking:      config.ThinkingConfig{Mode: "anthropic-adaptive", Efforts: []string{"low", "medium", "high"}, DefaultLevel: "high"},
			}},
		},
		{
			ID:      "qwen",
			Name:    "Qwen",
			Enabled: true,
			API:     "anthropic-messages",
			BaseURL: "https://api.qwen.example.com",
			APIKey:  config.NewSecret("sk-qw"),
			Models: []config.ModelConfig{{
				ID:            "qwen4-max",
				Alias:         "qwen4-max",
				Name:          "Qwen 4 Max",
				Enabled:       true,
				Reasoning:     true,
				Inputs:        []string{"text", "image", "video"},
				ContextWindow: 1000000,
				MaxTokens:     393216,
				Thinking:      config.ThinkingConfig{Mode: "anthropic-adaptive", Efforts: []string{"low", "high", "xhigh"}, DefaultLevel: "high"},
			}},
		},
	}
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	srv := New(store, telemetry.NewStore(filepath.Join(dir, "data")))
	srv.cloudCode.overrideURL = mockCC.URL
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1internal:fetchAvailableModels", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer test-oauth-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var doc map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		t.Fatalf("decode: %v", err)
	}

	models := doc["models"].(map[string]any)
	// Native Gemini model must remain intact
	if _, ok := models["gemini-4-neon-high"]; !ok {
		t.Fatalf("native Gemini model was lost")
	}
	// Real models injected cleanly with @effort suffix (no byom/fast or byom/pro!)
	mm, ok := models["byom/minimax-m3.1-flash-high"].(map[string]any)
	if !ok || mm["modelUrl"] != "gemini-api://MiniMax-M3.1-Flash@high" {
		t.Fatalf("expected MiniMax-M3.1-Flash@high injected cleanly, got: %+v", models)
	}
	qw, ok := models["byom/qwen4-max-high"].(map[string]any)
	if !ok || qw["modelUrl"] != "gemini-api://qwen4-max@high" {
		t.Fatalf("expected qwen4-max@high injected cleanly, got: %+v", models)
	}
	if _, hasFast := models["byom/fast"]; hasFast {
		t.Fatalf("unexpected byom/fast alias present")
	}

	grouped := doc["groupedModels"].(map[string]any)
	mmGroup, ok := grouped["byom/minimax-m3.1-flash"].(map[string]any)
	if !ok || mmGroup["defaultThinkingSuffix"] != "high" {
		t.Fatalf("expected groupedModels entry for MiniMax with defaultThinkingSuffix=high, got %+v", mmGroup)
	}
	qwGroup, ok := grouped["byom/qwen4-max"].(map[string]any)
	if !ok || qwGroup["defaultThinkingSuffix"] != "high" {
		t.Fatalf("expected groupedModels entry for Qwen with defaultThinkingSuffix=high, got %+v", qwGroup)
	}
}

func TestCloudCodeListExperimentsInjectsBYOMExecutors(t *testing.T) {
	mockCC := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1internal:listExperiments" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"experimentIds": [123],
			"flags": [
				{"name": "some-other-flag", "boolValue": true},
				{"name": "orchestrator-model-roles", "stringValue": "{\"orchestrators\":[\"gemini-4-neon\"],\"executors\":[\"gemini-4-hydrogen\",\"claude-sonnet-5-5\"]}"}
			]
		}`))
	}))
	defer mockCC.Close()

	dir := t.TempDir()
	store, err := config.NewStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	cfg := store.Get()
	cfg.Providers = []config.ProviderConfig{{
		ID:      "qwen",
		Name:    "Qwen",
		Enabled: true,
		API:     "anthropic-messages",
		BaseURL: "https://api.qwen.example.com",
		APIKey:  config.NewSecret("sk-qw"),
		Models: []config.ModelConfig{{
			ID: "qwen4-max", Alias: "qwen4-max", Name: "Qwen 4 Max", Enabled: true,
		}},
	}}
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	srv := New(store, telemetry.NewStore(filepath.Join(dir, "data")))
	srv.cloudCode.overrideURL = mockCC.URL
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/v1internal:listExperiments", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()

	var doc struct {
		Flags []struct {
			Name        string `json:"name"`
			StringValue string `json:"stringValue"`
		} `json:"flags"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	var rolesRaw string
	for _, f := range doc.Flags {
		if f.Name == "orchestrator-model-roles" {
			rolesRaw = f.StringValue
		}
	}
	if rolesRaw == "" {
		t.Fatalf("missing orchestrator-model-roles flag in %+v", doc.Flags)
	}
	var roles struct {
		Orchestrators []string `json:"orchestrators"`
		Executors     []string `json:"executors"`
	}
	if err := json.Unmarshal([]byte(rolesRaw), &roles); err != nil {
		t.Fatalf("unmarshal roles: %v", err)
	}
	wantOrch := []string{"gemini-4-neon", "byom/qwen4-max"}
	if strings.Join(roles.Orchestrators, ",") != strings.Join(wantOrch, ",") {
		t.Fatalf("expected orchestrators %v, got %v", wantOrch, roles.Orchestrators)
	}
	wantExec := []string{"gemini-4-hydrogen", "claude-sonnet-5-5", "byom/qwen4-max"}
	if strings.Join(roles.Executors, ",") != strings.Join(wantExec, ",") {
		t.Fatalf("expected executors %v, got %v", wantExec, roles.Executors)
	}
}

func TestAICodeFetchConfigInjectsBYOMExecutors(t *testing.T) {
	mockAI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1alpha:fetchConfig" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"experimentConfig": {
				"enabledExperimentIds": [42],
				"experimentFlags": [
					{"name": "orchestrator-model-roles", "stringValue": "{\"orchestrators\":[\"gemini-4-neon\"],\"executors\":[\"gemini-4-hydrogen\"]}"}
				]
			}
		}`))
	}))
	defer mockAI.Close()

	dir := t.TempDir()
	store, err := config.NewStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	cfg := store.Get()
	cfg.Providers = []config.ProviderConfig{{
		ID:      "minimax",
		Name:    "Minimax",
		Enabled: true,
		API:     "anthropic-messages",
		BaseURL: "https://api.minimax.example.com",
		APIKey:  config.NewSecret("sk-mm"),
		Models: []config.ModelConfig{{
			ID: "MiniMax-M3.1-Flash", Alias: "minimax-m3.1-flash", Name: "MiniMax M3.1 Flash", Enabled: true,
		}},
	}}
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	srv := New(store, telemetry.NewStore(filepath.Join(dir, "data")))
	srv.cloudCode.aiCodeOverride = mockAI.URL
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/v1alpha:fetchConfig")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var doc struct {
		ExperimentConfig struct {
			ExperimentFlags []struct {
				Name        string `json:"name"`
				StringValue string `json:"stringValue"`
			} `json:"experimentFlags"`
		} `json:"experimentConfig"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(doc.ExperimentConfig.ExperimentFlags) != 1 {
		t.Fatalf("expected 1 flag, got %+v", doc.ExperimentConfig.ExperimentFlags)
	}
	var roles struct {
		Orchestrators []string `json:"orchestrators"`
		Executors     []string `json:"executors"`
	}
	if err := json.Unmarshal([]byte(doc.ExperimentConfig.ExperimentFlags[0].StringValue), &roles); err != nil {
		t.Fatalf("unmarshal roles: %v", err)
	}
	wantOrch := "gemini-4-neon,byom/minimax-m3.1-flash"
	if strings.Join(roles.Orchestrators, ",") != wantOrch {
		t.Fatalf("expected orchestrators %s, got %v", wantOrch, roles.Orchestrators)
	}
	want := "gemini-4-hydrogen,byom/minimax-m3.1-flash"
	if strings.Join(roles.Executors, ",") != want {
		t.Fatalf("expected executors %s, got %v", want, roles.Executors)
	}
}
