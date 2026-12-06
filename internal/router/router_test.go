package router

import (
	"testing"
	"time"

	"agy-byom/internal/config"
	"agy-byom/internal/protocol"
)

func testConfig() config.Config {
	cfg := config.DefaultConfig()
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
				Enabled:       true,
				Inputs:        []string{"text"},
				SupportsTools: true,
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
				Enabled:       true,
				Inputs:        []string{"text", "image", "video"},
				SupportsTools: true,
			}},
		},
	}
	config.AutoConfigureSmartRouting(&cfg)
	return cfg
}

func TestIsExplicitlyConfiguredModelDoesNotTreatTierMatchesAsModelAliases(t *testing.T) {
	cfg := testConfig()
	cfg.Routing.TierMap["pro"] = "qwen/qwen4-max"

	if !IsConfiguredModel(cfg, "gemini-4-neon") {
		t.Fatal("expected legacy configured-model predicate to include pro tier matches")
	}
	if IsExplicitlyConfiguredModel(cfg, "gemini-4-neon") {
		t.Fatal("native Gemini tier name must not count as an explicit BYOM model")
	}
	if !IsExplicitlyConfiguredModel(cfg, "qwen4-max") {
		t.Fatal("configured model ID should be explicit")
	}
	if !IsExplicitlyConfiguredModel(cfg, "minimax-m3.1-flash") {
		t.Fatal("configured model alias should be explicit")
	}
}

func TestTierAndMultimodalAndBackgroundRouting(t *testing.T) {
	cfg := testConfig()
	guard := NewGuard(cfg.Guardrails)

	// 1. Flash tier -> MiniMax
	plan, err := Resolve(cfg, "flash", protocol.RequestSignals{}, guard)
	if err != nil {
		t.Fatalf("resolve flash: %v", err)
	}
	if plan.Primary.Ref != "minimax/MiniMax-M3.1-Flash" {
		t.Fatalf("expected minimax for flash, got %s", plan.Primary.Ref)
	}

	// 2. Pro tier -> Qwen
	plan, err = Resolve(cfg, "pro", protocol.RequestSignals{}, guard)
	if err != nil {
		t.Fatalf("resolve pro: %v", err)
	}
	if plan.Primary.Ref != "qwen/qwen4-max" {
		t.Fatalf("expected qwen for pro, got %s", plan.Primary.Ref)
	}

	// 3. Request targeting MiniMax with image -> auto-reroutes to Qwen
	plan, err = Resolve(cfg, "minimax-m3.1-flash", protocol.RequestSignals{HasImage: true}, guard)
	if err != nil {
		t.Fatalf("resolve multimodal: %v", err)
	}
	if plan.Primary.Ref != "qwen/qwen4-max" || plan.Primary.Reason != "multimodal-reroute" {
		t.Fatalf("expected multimodal reroute to qwen, got %s (%s)", plan.Primary.Ref, plan.Primary.Reason)
	}

	// 4. Background title generation targeting Pro -> guarded to MiniMax minimal effort
	plan, err = Resolve(cfg, "qwen4-max", protocol.RequestSignals{
		SystemPreview: "Generate a short title for this conversation",
	}, guard)
	if err != nil {
		t.Fatalf("resolve background: %v", err)
	}
	if plan.Primary.Ref != "minimax/MiniMax-M3.1-Flash" || plan.Primary.Reason != "background-guard" || plan.Primary.EffortOverride != "minimal" {
		t.Fatalf("expected background guard -> minimax minimal, got %+v", plan.Primary)
	}

	// 4b. A normal interactive turn on the user's chosen model must NOT be
	// rerouted by the background guard (keeps model choice + prompt cache).
	plan, err = Resolve(cfg, "qwen4-max", protocol.RequestSignals{
		SystemPreview:   "You are a helpful coding assistant.",
		LastUserPreview: "Please refactor this function and add tests.",
		HasTools:        true,
	}, guard)
	if err != nil {
		t.Fatalf("resolve interactive: %v", err)
	}
	if plan.Primary.Ref != "qwen/qwen4-max" || plan.Primary.Reason != "direct" {
		t.Fatalf("expected direct qwen route for interactive turn, got %s (%s)", plan.Primary.Ref, plan.Primary.Reason)
	}

	// 5. Circuit breaker open on minimax -> immediate failover to qwen
	for i := 0; i < cfg.Guardrails.BreakerFailureLimit; i++ {
		guard.RecordFailure("minimax", "503 upstream")
	}
	plan, err = Resolve(cfg, "minimax-m3.1-flash", protocol.RequestSignals{}, guard)
	if err != nil {
		t.Fatalf("resolve failover: %v", err)
	}
	if plan.Primary.Ref != "qwen/qwen4-max" || plan.Primary.Reason != "breaker-failover" {
		t.Fatalf("expected breaker failover to qwen, got %s (%s)", plan.Primary.Ref, plan.Primary.Reason)
	}
}

func TestTierStrictMatchAndHalfOpenSingleProbe(t *testing.T) {
	cfg := testConfig()
	guard := NewGuard(cfg.Guardrails)

	// Substring false-positive regression: "prometheus" must NOT match "pro" tier
	plan, err := Resolve(cfg, "prometheus", protocol.RequestSignals{}, guard)
	if err != nil {
		t.Fatalf("resolve prometheus: %v", err)
	}
	if plan.Primary.Reason != "default" {
		t.Fatalf("expected prometheus to fall back to default route, got reason=%s", plan.Primary.Reason)
	}

	// Half-open single-probe gate: after cooldown expires, only 1 concurrent probe is allowed
	b := guard.getOrCreate("minimax")
	b.consecutiveFailures = cfg.Guardrails.BreakerFailureLimit
	b.openUntil = time.Now().Add(-time.Millisecond)
	if !guard.AllowProvider("minimax") {
		t.Fatalf("expected first half-open probe to be allowed")
	}
	if guard.AllowProvider("minimax") {
		t.Fatalf("expected second concurrent half-open probe to be blocked until first completes")
	}
	guard.RecordSuccess("minimax")
	if !guard.AllowProvider("minimax") {
		t.Fatalf("expected provider allowed again after RecordSuccess")
	}
}

func TestResolveOrchestratorPlaceholder(t *testing.T) {
	cfg := testConfig()
	guard := NewGuard(cfg.Guardrails)

	cfg.Antigravity.UnlockOrchestrator = true
	plan, err := Resolve(cfg, "gemini-pro-orchestrator", protocol.RequestSignals{}, guard)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if plan.Primary.Reason != "orchestrator-placeholder" {
		t.Fatalf("expected orchestrator-placeholder route, got %q (%s)", plan.Primary.Reason, plan.Primary.Ref)
	}
	if plan.Primary.Ref != "minimax/MiniMax-M3.1-Flash" {
		t.Fatalf("expected first orchestrator-role BYOM model, got %s", plan.Primary.Ref)
	}

	// Disabled: the placeholder name must not take the placeholder route.
	cfg.Antigravity.UnlockOrchestrator = false
	plan, err = Resolve(cfg, "gemini-pro-orchestrator", protocol.RequestSignals{}, guard)
	if err == nil && plan.Primary.Reason == "orchestrator-placeholder" {
		t.Fatalf("placeholder route active while unlock disabled")
	}
}

func TestResolvePreservesExactConfiguredModelBeforeModelPrefix(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Antigravity.ModelPrefix = "custom/"
	cfg.Providers = []config.ProviderConfig{
		{ID: "first", Name: "First", Enabled: true, Models: []config.ModelConfig{{ID: "foo", Alias: "foo", Enabled: true}}},
		{ID: "custom", Name: "Custom", Enabled: true, Models: []config.ModelConfig{{ID: "foo", Alias: "foo", Enabled: true}}},
	}

	got, ok := ResolveExplicitModel(cfg, "custom/foo")
	if !ok || got.Ref != "custom/foo" {
		t.Fatalf("ResolveExplicitModel(custom/foo) = %+v, %t; want custom/foo", got, ok)
	}
	plan, err := Resolve(cfg, "custom/foo", protocol.RequestSignals{}, nil)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if plan.Primary.Ref != "custom/foo" {
		t.Fatalf("Resolve(custom/foo) = %q, want exact catalog target custom/foo", plan.Primary.Ref)
	}
}

func TestExplicitModelsProviderRefPrecedesModelsPrefix(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Antigravity.ModelPrefix = "models/"
	cfg.Providers = []config.ProviderConfig{
		{ID: "first", Name: "First", Enabled: true, Models: []config.ModelConfig{{ID: "foo", Alias: "first-foo", Enabled: true}}},
		{ID: "models", Name: "Models", Enabled: true, Models: []config.ModelConfig{{ID: "foo", Alias: "models-foo", Enabled: true}}},
		{ID: "google", Name: "Google", Enabled: true, Models: []config.ModelConfig{{ID: "models/gemini-flash", Alias: "gemini-flash", Enabled: true}}},
	}

	target, ok := ResolveExplicitModel(cfg, "models/foo")
	if !ok || target.Ref != "models/foo" {
		t.Fatalf("ResolveExplicitModel(models/foo) = %+v, %t; want provider models", target, ok)
	}
	if !IsExplicitlyConfiguredModel(cfg, "models/foo") {
		t.Fatal("provider-qualified models/foo must be explicitly configured")
	}
	plan, err := Resolve(cfg, "models/foo", protocol.RequestSignals{}, nil)
	if err != nil || plan.Primary.Ref != "models/foo" {
		t.Fatalf("Resolve(models/foo) = %+v, %v; want provider models", plan, err)
	}

	// Google AI Studio stores IDs with a leading models/ and must retain its
	// intentionally supported bare-ID alias after prefix normalization.
	for _, model := range []string{"gemini-flash", "models/gemini-flash"} {
		if got, ok := ResolveExplicitModel(cfg, model); !ok || got.Ref != "google/models/gemini-flash" {
			t.Fatalf("ResolveExplicitModel(%s) = %+v, %t; want Google model", model, got, ok)
		}
		if !IsExplicitlyConfiguredModel(cfg, model) {
			t.Errorf("IsExplicitlyConfiguredModel(%s) = false", model)
		}
		plan, err := Resolve(cfg, model, protocol.RequestSignals{}, nil)
		if err != nil || plan.Primary.Ref != "google/models/gemini-flash" {
			t.Errorf("Resolve(%s) = %+v, %v; want Google model", model, plan, err)
		}
	}
}

func TestBuildCatalogMatchesModelsPrefixID(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Providers = []config.ProviderConfig{{
		ID:      "gemini-api-1",
		Name:    "Google AI Studio 1",
		Enabled: true,
		API:     "openai-compatible",
		BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai",
		APIKey:  config.NewSecret("sk-gem"),
		Models: []config.ModelConfig{{
			ID:      "models/gemini-3.8-flash",
			Alias:   "models-gemini-3.8-flash",
			Name:    "Gemini 3.8 Flash",
			Enabled: true,
		}},
	}, {
		ID:      "backup",
		Name:    "Backup",
		Enabled: true,
		API:     "openai-compatible",
		BaseURL: "https://api.backup.example.com/v1",
		APIKey:  config.NewSecret("sk-bk"),
		Models: []config.ModelConfig{{
			ID:      "backup-model",
			Alias:   "backup-model",
			Enabled: true,
		}},
	}}
	cfg.Routing.DefaultModel = "backup/backup-model"
	guard := NewGuard(cfg.Guardrails)

	plan, err := Resolve(cfg, "models/gemini-3.8-flash", protocol.RequestSignals{}, guard)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if plan.Primary.Ref != "gemini-api-1/models/gemini-3.8-flash" || plan.Primary.Reason != "direct" {
		t.Fatalf("expected direct route to models/gemini-3.8-flash, got %s (%s)", plan.Primary.Ref, plan.Primary.Reason)
	}
}
