package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const sampleOMPYAML = `providers:
  minimax:
    baseUrl: https://api.minimax.example.com
    api: anthropic-messages
    auth: apiKey
    apiKey: sk-test-minimax-secret-123456
    models:
    - id: MiniMax-M3.1-Flash
      name: MiniMax M3.1 Flash
      api: anthropic-messages
      reasoning: true
      thinking:
        mode: anthropic-adaptive
        efforts:
        - minimal
        - low
        - medium
        - high
        - xhigh
        - max
        defaultLevel: high
      contextWindow: 1000000
      maxTokens: 512000
      supportsTools: true
  qwen:
    baseUrl: https://api.qwen.example.com
    api: anthropic-messages
    auth: apiKey
    apiKey: sk-test-qwen-secret-987654
    models:
    - id: qwen4-max
      name: Qwen 4 Max
      api: anthropic-messages
      input:
      - text
      - image
      - video
      reasoning: true
      thinking:
        mode: anthropic-adaptive
        efforts:
        - low
        - high
        - xhigh
        defaultLevel: high
      contextWindow: 1000000
      maxTokens: 393216
      supportsTools: true
`

func TestParseOMPModelsYAMLAndSmartRouting(t *testing.T) {
	providers, err := ParseOMPModelsYAML(sampleOMPYAML)
	if err != nil {
		t.Fatalf("ParseOMPModelsYAML error: %v", err)
	}
	if len(providers) != 2 {
		t.Fatalf("expected 2 providers, got %d", len(providers))
	}
	mm := providers[0]
	if mm.ID != "minimax" || mm.BaseURL != "https://api.minimax.example.com" || mm.API != "anthropic-messages" {
		t.Fatalf("unexpected minimax provider: %+v", mm)
	}
	if mm.APIKey.Expose() != "sk-test-minimax-secret-123456" {
		t.Fatalf("unexpected minimax api key")
	}
	if len(mm.Models) != 1 || mm.Models[0].ID != "MiniMax-M3.1-Flash" || len(mm.Models[0].Thinking.Efforts) != 6 {
		t.Fatalf("unexpected minimax model: %+v", mm.Models)
	}

	qw := providers[1]
	if qw.ID != "qwen" || len(qw.Models) != 1 || !qw.Models[0].SupportsMedia("video") || !qw.Models[0].SupportsMedia("image") {
		t.Fatalf("unexpected qwen model: %+v", qw)
	}

	cfg := DefaultConfig()
	MergeOMPIntoConfig(&cfg, providers)
	if cfg.Routing.TierMap["flash"] != "minimax/MiniMax-M3.1-Flash" {
		t.Fatalf("expected flash tier -> minimax, got %q", cfg.Routing.TierMap["flash"])
	}
	if cfg.Routing.TierMap["pro"] != "qwen/qwen4-max" {
		t.Fatalf("expected pro tier -> qwen, got %q", cfg.Routing.TierMap["pro"])
	}
	if cfg.Routing.MultimodalModel != "qwen/qwen4-max" {
		t.Fatalf("expected multimodal -> qwen, got %q", cfg.Routing.MultimodalModel)
	}
	if cfg.Routing.BackgroundModel != "minimax/MiniMax-M3.1-Flash" {
		t.Fatalf("expected background -> minimax, got %q", cfg.Routing.BackgroundModel)
	}
}

func TestSecretRedactionAndVaultRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	providers, err := ParseOMPModelsYAML(sampleOMPYAML)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	cfg := store.Get()
	MergeOMPIntoConfig(&cfg, providers)
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Verify standard JSON marshaling never leaks raw secrets
	publicJSON, err := json.Marshal(store.Get())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(publicJSON), "sk-test-minimax-secret-123456") {
		t.Fatalf("raw secret leaked in public JSON: %s", string(publicJSON))
	}

	// Verify UpdateFromAPI preserves stored secret when UI sends masked placeholder
	incoming := store.Get()
	incoming.Providers[0].APIKey = NewSecret(incoming.Providers[0].APIKey.Masked())
	updated, err := store.UpdateFromAPI(incoming)
	if err != nil {
		t.Fatalf("UpdateFromAPI: %v", err)
	}
	if updated.Providers[0].APIKey.Expose() != "sk-test-minimax-secret-123456" {
		t.Fatalf("secret was lost during masked UI update")
	}

	// Verify file permissions are 0600 on Unix (Windows has no POSIX mode bits;
	// vault protection there relies on the user-profile ACL).
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 permissions, got %o", info.Mode().Perm())
	}
}

func TestSSRFValidation(t *testing.T) {
	if err := ValidateUpstreamURL("https://api.minimax.example.com", false); err != nil {
		t.Fatalf("expected valid https url: %v", err)
	}
	if err := ValidateUpstreamURL("http://127.0.0.1:8080", false); err != nil {
		t.Fatalf("expected valid localhost url: %v", err)
	}
	if err := ValidateUpstreamURL("http://192.168.1.50:8080", false); err == nil {
		t.Fatalf("expected LAN http url to be rejected when allowInsecureLan=false")
	}
	if err := ValidateUpstreamURL("http://192.168.1.50:8080", true); err != nil {
		t.Fatalf("expected LAN http url allowed when opt-in enabled: %v", err)
	}
	if err := ValidateUpstreamURL("https://169.254.169.254/latest/meta-data", true); err == nil {
		t.Fatalf("expected metadata endpoint to be blocked")
	}
	if err := ValidateListenHost("0.0.0.0"); err == nil {
		t.Fatalf("expected 0.0.0.0 bind to be rejected")
	}
}

func TestStoreLoadValidatesAndCustomHeadersMasked(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	// Hand-edited 0.0.0.0 host must be rejected on Store.Load()
	badJSON := `{"schemaVersion":1,"server":{"host":"0.0.0.0","port":24180}}`
	if err := os.WriteFile(path, []byte(badJSON), 0o600); err != nil {
		t.Fatalf("write bad config: %v", err)
	}
	if _, err := NewStore(path); err == nil {
		t.Fatalf("expected NewStore to reject hand-edited 0.0.0.0 host")
	}

	// CustomHeaders masked on JSON marshal and preserved across UpdateFromAPI
	path2 := filepath.Join(dir, "config2.json")
	store, err := NewStore(path2)
	if err != nil {
		t.Fatalf("NewStore2: %v", err)
	}
	cfg := store.Get()
	cfg.Providers = []ProviderConfig{{
		ID:            "p1",
		Name:          "P1",
		Enabled:       true,
		API:           "anthropic-messages",
		BaseURL:       "https://api.minimax.example.com",
		AuthType:      "apiKey",
		APIKey:        NewSecret("sk-real-secret-9999"),
		CustomHeaders: map[string]string{"X-Gateway": "gw-secret-value-8888"},
		Models:        []ModelConfig{{ID: "m1", Alias: "m1", Enabled: true}},
	}}
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	pub, _ := json.Marshal(store.Get())
	if strings.Contains(string(pub), "gw-secret-value-8888") {
		t.Fatalf("CustomHeaders raw value leaked in public JSON: %s", string(pub))
	}

	incoming := store.Get()
	incoming.Providers[0].APIKey = NewSecret(incoming.Providers[0].APIKey.Masked())
	incoming.Providers[0].CustomHeaders["X-Gateway"] = NewSecret("gw-secret-value-8888").Masked()
	updated, err := store.UpdateFromAPI(incoming)
	if err != nil {
		t.Fatalf("UpdateFromAPI: %v", err)
	}
	if updated.Providers[0].CustomHeaders["X-Gateway"] != "gw-secret-value-8888" {
		t.Fatalf("expected CustomHeaders secret preserved, got %q", updated.Providers[0].CustomHeaders["X-Gateway"])
	}

	// New provider cannot persist masked placeholder as key
	incoming.Providers = append(incoming.Providers, ProviderConfig{
		ID:       "p2",
		Enabled:  true,
		BaseURL:  "https://api.minimax.example.com",
		AuthType: "apiKey",
		APIKey:   NewSecret("sk-a••••9f2e"),
		Models:   []ModelConfig{{ID: "m2", Alias: "m2", Enabled: true}},
	})
	if _, err := store.UpdateFromAPI(incoming); err == nil {
		t.Fatalf("expected masked placeholder for new provider to be rejected")
	}

	// Windows CRLF line endings in models.yml must parse identically
	crlf := strings.ReplaceAll(sampleOMPYAML, "\n", "\r\n")
	provsCRLF, err := ParseOMPModelsYAML(crlf)
	if err != nil || len(provsCRLF) != 2 || len(provsCRLF[0].Models) != 1 || len(provsCRLF[1].Models) != 1 {
		t.Fatalf("CRLF OMP parse failed: err=%v provs=%+v", err, provsCRLF)
	}

	// Generic provider API dialect aliases must normalize cleanly
	aliasYAML := `providers:
  my_oai:
    baseUrl: https://api.openai.example.com/v1
    api: openai-completions
    apiKey: sk-openai-test-123456
    models:
    - id: gpt-custom
      name: GPT Custom
`
	aliasProvs, err := ParseOMPModelsYAML(aliasYAML)
	if err != nil || len(aliasProvs) != 1 || aliasProvs[0].API != "openai-compatible" || aliasProvs[0].AuthType != "bearer" {
		t.Fatalf("expected openai-completions to normalize to openai-compatible/bearer, got err=%v prov=%+v", err, aliasProvs)
	}
}

func TestParseOMPPerModelBaseURLSplit(t *testing.T) {
	yml := `providers:
  host:
    baseUrl: https://main.example.com
    api: anthropic-messages
    auth: apiKey
    apiKey: sk-test-split-123456
    models:
      - id: fast-model
        name: Fast Model
      - id: pro-model
        name: Pro Model
        baseUrl: https://other.example.com
`
	providers, err := ParseOMPModelsYAML(yml)
	if err != nil {
		t.Fatalf("ParseOMPModelsYAML error: %v", err)
	}
	if len(providers) != 2 {
		t.Fatalf("expected 2 providers (main + split), got %d: %+v", len(providers), providers)
	}
	main, split := providers[0], providers[1]
	if main.ID != "host" || len(main.Models) != 1 || main.Models[0].ID != "fast-model" {
		t.Fatalf("unexpected main provider: %+v", main)
	}
	if split.ID != "host-pro-model" || split.BaseURL != "https://other.example.com" || len(split.Models) != 1 || split.Models[0].ID != "pro-model" {
		t.Fatalf("unexpected split provider: %+v", split)
	}
	if split.APIKey.Expose() != "sk-test-split-123456" || split.AuthType != "apiKey" || split.API != "anthropic-messages" {
		t.Fatalf("split provider must inherit credentials: %+v", split)
	}

	cfg := DefaultConfig()
	cfg.Providers = []ProviderConfig{{ID: "host", Name: "Host", Enabled: true, API: "anthropic-messages", AuthType: "apiKey", BaseURL: "https://main.example.com", Models: []ModelConfig{{ID: "pro-model", Name: "Pro Model", Enabled: true}}}}
	cfg.Routing.TierMap = map[string]string{"pro": "host/pro-model"}
	cfg.Routing.FallbackOrder = []string{"host/pro-model"}
	MergeOMPIntoConfig(&cfg, providers)
	if cfg.Routing.TierMap["pro"] != "host-pro-model/pro-model" {
		t.Fatalf("expected pro tier remapped to split provider, got %q", cfg.Routing.TierMap["pro"])
	}
	for _, ref := range cfg.Routing.FallbackOrder {
		if ref == "host/pro-model" {
			t.Fatalf("stale fallback ref survived merge: %v", cfg.Routing.FallbackOrder)
		}
	}
}
