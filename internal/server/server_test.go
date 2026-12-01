package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"agy-byom/internal/config"
	"agy-byom/internal/protocol"
	"agy-byom/internal/telemetry"
)

func TestEndToEndGeminiToAnthropicProxyAndUI(t *testing.T) {
	// 1. Spin up mock Anthropic Messages upstream (both unary and SSE)
	mockUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if r.Header.Get("x-api-key") != "sk-secret-unit-test" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req protocol.AnthropicRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_s1\",\"usage\":{\"input_tokens\":50,\"cache_read_input_tokens\":40}}}\n\n")
			_, _ = io.WriteString(w, "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\"}}\n\n")
			_, _ = io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Hello from \"}}\n\n")
			_, _ = io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\""+req.Model+"\"}}\n\n")
			_, _ = io.WriteString(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":12}}\n\n")
			_, _ = io.WriteString(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(protocol.AnthropicResponse{
			ID:         "msg_u1",
			Type:       "message",
			Role:       "assistant",
			Model:      req.Model,
			StopReason: "end_turn",
			Content:    []protocol.AnthropicContentBlock{{Type: "text", Text: "Unary reply from " + req.Model}},
			Usage:      protocol.AnthropicUsage{InputTokens: 30, OutputTokens: 10, CacheReadInputTokens: 20},
		})
	}))
	defer mockUpstream.Close()

	// 2. Configure agy-byom server pointing to mock loopback upstream
	dir := t.TempDir()
	store, err := config.NewStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	cfg := store.Get()
	cfg.Providers = []config.ProviderConfig{
		{
			ID:       "minimax",
			Name:     "Minimax",
			Enabled:  true,
			API:      "anthropic-messages",
			BaseURL:  mockUpstream.URL,
			AuthType: "apiKey",
			APIKey:   config.NewSecret("sk-secret-unit-test"),
			Models: []config.ModelConfig{{
				ID:            "MiniMax-M3.1-Flash",
				Alias:         "minimax-m3.1-flash",
				Name:          "MiniMax M3.1 Flash",
				Enabled:       true,
				Inputs:        []string{"text"},
				SupportsTools: true,
				ContextWindow: 1000000,
				MaxTokens:     512000,
			}},
		},
		{
			ID:       "qwen",
			Name:     "Qwen",
			Enabled:  true,
			API:      "anthropic-messages",
			BaseURL:  mockUpstream.URL,
			AuthType: "apiKey",
			APIKey:   config.NewSecret("sk-secret-unit-test"),
			Models: []config.ModelConfig{{
				ID:            "qwen4-max",
				Alias:         "qwen4-max",
				Name:          "Qwen 4 Max",
				Enabled:       true,
				Inputs:        []string{"text", "image", "video"},
				SupportsTools: true,
				ContextWindow: 1000000,
				MaxTokens:     393216,
			}},
		},
	}
	config.AutoConfigureSmartRouting(&cfg)
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	tel := telemetry.NewStore(filepath.Join(dir, "data"))
	srv := New(store, tel)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 3. Test SSE streaming request targeting flash -> routes to MiniMax-M3.1-Flash
	reqBody := `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`
	res, err := http.Post(ts.URL+"/v1beta/models/byom-fast:streamGenerateContent?alt=sse", "application/json", strings.NewReader(reqBody))
	if err != nil {
		t.Fatalf("SSE post: %v", err)
	}
	bodyBytes, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", res.StatusCode, string(bodyBytes))
	}
	if !strings.Contains(string(bodyBytes), "MiniMax-M3.1-Flash") {
		t.Fatalf("expected SSE output to mention MiniMax-M3.1-Flash, got: %s", string(bodyBytes))
	}

	// 4. Test multimodal unary request targeting minimax -> auto-reroutes to qwen4-max
	imgReq := `{"contents":[{"role":"user","parts":[{"text":"describe"},{"inlineData":{"mimeType":"image/png","data":"iVBORw0KGgo="}}]}]}`
	res2, err := http.Post(ts.URL+"/models/minimax-m3.1-flash:generateContent", "application/json", strings.NewReader(imgReq))
	if err != nil {
		t.Fatalf("unary post: %v", err)
	}
	var gResp protocol.GeminiResponse
	_ = json.NewDecoder(res2.Body).Decode(&gResp)
	res2.Body.Close()
	if res2.Header.Get("X-BYOM-Route") != "multimodal-reroute" || res2.Header.Get("X-BYOM-Model") != "qwen4-max" {
		t.Fatalf("expected multimodal reroute to qwen4-max, got headers route=%s model=%s", res2.Header.Get("X-BYOM-Route"), res2.Header.Get("X-BYOM-Model"))
	}

	// 5. Verify Admin API never leaks raw API keys and blocks cross-origin CSRF
	cfgReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/config", nil)
	cfgRes, err := http.DefaultClient.Do(cfgReq)
	if err != nil {
		t.Fatalf("GET config: %v", err)
	}
	cfgBody, _ := io.ReadAll(cfgRes.Body)
	cfgRes.Body.Close()
	if strings.Contains(string(cfgBody), "sk-secret-unit-test") {
		t.Fatalf("raw API key leaked in /api/v1/config response!")
	}

	evilReq, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/config", bytes.NewReader([]byte(`{}`)))
	evilReq.Header.Set("Origin", "https://evil.example.com")
	evilRes, err := http.DefaultClient.Do(evilReq)
	if err != nil {
		t.Fatalf("CSRF test: %v", err)
	}
	evilRes.Body.Close()
	if evilRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 CSRF block, got %d", evilRes.StatusCode)
	}

	// 6. Verify root serves service JSON and the removed web dashboard is gone
	rootRes, err := http.Get(ts.URL + "/")
	if err != nil || rootRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /, got err=%v", err)
	}
	rootBody, _ := io.ReadAll(rootRes.Body)
	rootRes.Body.Close()
	if !strings.Contains(string(rootBody), "agy-byom") {
		t.Fatalf("expected service JSON on /, got %s", rootBody)
	}
	uiRes, err := http.Get(ts.URL + "/ui/")
	if err != nil {
		t.Fatalf("GET /ui/: %v", err)
	}
	uiRes.Body.Close()
	if uiRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on removed /ui/, got %d", uiRes.StatusCode)
	}

	// 7. Verify telemetry recorded both requests
	sum := tel.Summary(10)
	if sum.TotalRequests != 2 {
		t.Fatalf("expected 2 recorded requests, got %d", sum.TotalRequests)
	}
}

func TestAdminSecurityHardeningAndTelemetryRedaction(t *testing.T) {
	echoUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect-meta/v1/messages" {
			http.Redirect(w, r, "https://169.254.169.254/latest/meta-data", http.StatusFound)
			return
		}
		http.Error(w, `invalid request echoing SECRET_PROMPT_CANARY_XYZ`, http.StatusBadRequest)
	}))
	defer echoUpstream.Close()

	dir := t.TempDir()
	store, err := config.NewStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	cfg := store.Get()
	cfg.Providers = []config.ProviderConfig{{
		ID:            "mm",
		Name:          "MM",
		Enabled:       true,
		API:           "anthropic-messages",
		BaseURL:       echoUpstream.URL,
		AuthType:      "apiKey",
		APIKey:        config.NewSecret("sk-mm-secret-9999"),
		CustomHeaders: map[string]string{"X-Gateway-Token": "tok-super-secret-header-123"},
		Models: []config.ModelConfig{{
			ID:      "MiniMax-M3.1-Flash",
			Alias:   "minimax-m3.1-flash",
			Enabled: true,
		}},
	}}
	config.AutoConfigureSmartRouting(&cfg)
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	tel := telemetry.NewStore(filepath.Join(dir, "data"))
	srv := New(store, tel)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. DNS rebinding protection: non-loopback Host header rejected
	hostReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/config", nil)
	hostReq.Host = "evil.example.com:24180"
	hostRes, err := http.DefaultClient.Do(hostReq)
	if err != nil {
		t.Fatalf("host check req: %v", err)
	}
	hostRes.Body.Close()
	if hostRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for non-loopback Host, got %d", hostRes.StatusCode)
	}

	// 2. Sec-Fetch-Site: cross-site rejected even without Origin
	sfsReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/overview", nil)
	sfsReq.Header.Set("Sec-Fetch-Site", "cross-site")
	sfsRes, err := http.DefaultClient.Do(sfsReq)
	if err != nil {
		t.Fatalf("sec-fetch-site req: %v", err)
	}
	sfsRes.Body.Close()
	if sfsRes.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Sec-Fetch-Site cross-site, got %d", sfsRes.StatusCode)
	}

	// 3. GET on destructive/state-changing endpoints rejected (405)
	for _, path := range []string{"/api/v1/metrics/reset", "/api/v1/breaker/reset", "/api/v1/antigravity/sync"} {
		res, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("expected 405 on GET %s, got %d", path, res.StatusCode)
		}
	}

	// 4. Non-JSON Content-Type rejected on mutation (415)
	putReq, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/config", strings.NewReader(`{}`))
	putReq.Header.Set("Content-Type", "text/plain")
	putRes, err := http.DefaultClient.Do(putReq)
	if err != nil {
		t.Fatalf("text/plain PUT: %v", err)
	}
	putRes.Body.Close()
	if putRes.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 for text/plain PUT, got %d", putRes.StatusCode)
	}

	// 5. CustomHeaders masked in /api/v1/config
	cfgRes, err := http.Get(ts.URL + "/api/v1/config")
	if err != nil {
		t.Fatalf("GET config: %v", err)
	}
	cfgBody, _ := io.ReadAll(cfgRes.Body)
	cfgRes.Body.Close()
	if strings.Contains(string(cfgBody), "tok-super-secret-header-123") {
		t.Fatalf("raw CustomHeaders value leaked in /api/v1/config: %s", string(cfgBody))
	}

	// 6. Upstream 400 prompt echo never reaches persisted telemetry
	proxyRes, err := http.Post(ts.URL+"/v1beta/models/minimax-m3.1-flash:generateContent", "application/json",
		strings.NewReader(`{"contents":[{"role":"user","parts":[{"text":"SECRET_PROMPT_CANARY_XYZ"}]}]}`))
	if err != nil {
		t.Fatalf("proxy post: %v", err)
	}
	proxyRes.Body.Close()
	sum := tel.Summary(10)
	if len(sum.RecentRequests) != 1 || strings.Contains(sum.RecentRequests[0].Error, "SECRET_PROMPT_CANARY_XYZ") {
		t.Fatalf("prompt text leaked into telemetry error: %+v", sum.RecentRequests)
	}

	// 7. Outbound redirect SSRF blocked
	cfg.Providers[0].BaseURL = echoUpstream.URL + "/redirect-meta"
	_ = store.Save(cfg)
	redirRes, err := http.Post(ts.URL+"/v1beta/models/minimax-m3.1-flash:generateContent", "application/json",
		strings.NewReader(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`))
	if err != nil {
		t.Fatalf("redirect test: %v", err)
	}
	redirBody, _ := io.ReadAll(redirRes.Body)
	redirRes.Body.Close()
	if !strings.Contains(string(redirBody), "blocked unsafe redirect") {
		t.Fatalf("expected blocked unsafe redirect error, got %s", string(redirBody))
	}
}

func TestDiscoverModelsDraftProbeAndSyncSave(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AGY_BYOM_CONFIG_DIR", filepath.Join(home, ".config", "agy-byom"))

	mockAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-draft-123456" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"gpt-4.1","name":"GPT 4.1"},{"id":"o4-mini"}]}`)
		case "/v1/chat/completions":
			_, _ = io.WriteString(w, `{"id":"chatcmpl-1","choices":[{"message":{"role":"assistant","content":"OK"}}],"usage":{"prompt_tokens":5,"completion_tokens":2}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockAPI.Close()

	store, err := config.NewStore(filepath.Join(home, ".config", "agy-byom", "config.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	tel := telemetry.NewStore(t.TempDir())
	srv := New(store, tel)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Discover models on unsaved draft provider
	discRes, err := http.Post(ts.URL+"/api/v1/providers/models", "application/json", strings.NewReader(`{
		"providerId":"openai-1",
		"baseUrl":"`+mockAPI.URL+`/v1",
		"api":"openai-compatible",
		"auth":"bearer",
		"apiKey":"sk-draft-123456"
	}`))
	if err != nil {
		t.Fatalf("discover POST: %v", err)
	}
	var discOut struct {
		OK     bool `json:"ok"`
		Models []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"models"`
	}
	_ = json.NewDecoder(discRes.Body).Decode(&discOut)
	discRes.Body.Close()
	if !discOut.OK || len(discOut.Models) != 2 || discOut.Models[0].ID != "gpt-4.1" {
		t.Fatalf("unexpected discover response: %+v", discOut)
	}

	// 2. Discover rejects SSRF metadata host
	ssrfRes, err := http.Post(ts.URL+"/api/v1/providers/models", "application/json", strings.NewReader(`{
		"baseUrl":"http://169.254.169.254/latest",
		"api":"openai-compatible",
		"auth":"none"
	}`))
	if err != nil {
		t.Fatalf("ssrf discover: %v", err)
	}
	ssrfRes.Body.Close()
	if ssrfRes.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for SSRF metadata discover, got %d", ssrfRes.StatusCode)
	}

	// 3. Probe unsaved draft model directly
	probeRes, err := http.Post(ts.URL+"/api/v1/providers/test", "application/json", strings.NewReader(`{
		"providerId":"openai-1",
		"modelId":"gpt-4.1",
		"baseUrl":"`+mockAPI.URL+`/v1",
		"api":"openai-compatible",
		"auth":"bearer",
		"apiKey":"sk-draft-123456"
	}`))
	if err != nil {
		t.Fatalf("draft probe: %v", err)
	}
	var probeOut struct {
		OK bool `json:"ok"`
	}
	_ = json.NewDecoder(probeRes.Body).Decode(&probeOut)
	probeRes.Body.Close()
	if !probeOut.OK {
		t.Fatalf("expected draft probe OK")
	}

	// 4. PUT /api/v1/config?sync=1 saves vault AND applies Antigravity sync
	cfg := config.DefaultConfig()
	cfg.Providers = []config.ProviderConfig{{
		ID:       "openai-1",
		Name:     "OpenAI 1",
		Enabled:  true,
		API:      "openai-compatible",
		BaseURL:  mockAPI.URL + "/v1",
		AuthType: "bearer",
		Models: []config.ModelConfig{{
			ID: "gpt-4.1", Alias: "gpt-4.1", Name: "GPT 4.1", Enabled: true,
			Inputs: []string{"text"}, ContextWindow: 128000, MaxTokens: 16384, SupportsTools: true,
		}},
	}}
	body, _ := json.Marshal(cfg)
	// Inject raw apiKey into JSON (ProviderConfig.MarshalJSON masks it for API responses)
	var bodyMap map[string]any
	_ = json.Unmarshal(body, &bodyMap)
	bodyMap["providers"].([]any)[0].(map[string]any)["apiKey"] = "sk-draft-123456"
	body, _ = json.Marshal(bodyMap)
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/config?sync=1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	saveRes, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("sync save PUT: %v", err)
	}
	var saveOut struct {
		OK        bool   `json:"ok"`
		Synced    bool   `json:"synced"`
		Error     string `json:"error"`
		SyncError string `json:"syncError"`
	}
	_ = json.NewDecoder(saveRes.Body).Decode(&saveOut)
	saveRes.Body.Close()
	if !saveOut.OK || !saveOut.Synced {
		t.Fatalf("expected ok=true synced=true, got %+v", saveOut)
	}
}

func TestTestToolsAndDetectLocalAndResponsesProxy(t *testing.T) {
	mockAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/responses" {
			_, _ = io.WriteString(w, `{"id":"resp_1","status":"completed","output":[{"type":"function_call","call_id":"call_1","name":"ping_check","arguments":"{\"message\":\"ok\"}"}],"usage":{"input_tokens":12,"output_tokens":6}}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer mockAPI.Close()

	dir := t.TempDir()
	store, err := config.NewStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	cfg := store.Get()
	cfg.Providers = []config.ProviderConfig{{
		ID:       "openai-resp",
		Name:     "OpenAI Responses",
		Enabled:  true,
		API:      "openai-responses",
		BaseURL:  mockAPI.URL + "/v1",
		AuthType: "bearer",
		APIKey:   config.NewSecret("sk-resp-test"),
		Models: []config.ModelConfig{{
			ID: "gpt-5.4", Alias: "gpt-5.4", Name: "GPT 5.4", Enabled: true, SupportsTools: true,
		}},
	}}
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	srv := New(store, telemetry.NewStore(filepath.Join(dir, "data")))
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Test tools probe on openai-responses provider
	ttRes, err := http.Post(ts.URL+"/api/v1/providers/test-tools", "application/json", strings.NewReader(`{
		"providerId":"openai-resp",
		"modelId":"gpt-5.4"
	}`))
	if err != nil {
		t.Fatalf("test-tools: %v", err)
	}
	var ttOut struct {
		OK         bool   `json:"ok"`
		ToolCalled bool   `json:"toolCalled"`
		ToolName   string `json:"toolName"`
	}
	_ = json.NewDecoder(ttRes.Body).Decode(&ttOut)
	ttRes.Body.Close()
	if !ttOut.OK || !ttOut.ToolCalled || ttOut.ToolName != "ping_check" {
		t.Fatalf("expected tool probe OK with ping_check, got %+v", ttOut)
	}

	// 2. Detect local returns 200 OK JSON
	dlRes, err := http.Get(ts.URL + "/api/v1/providers/detect-local")
	if err != nil {
		t.Fatalf("detect-local: %v", err)
	}
	dlRes.Body.Close()
	if dlRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 from detect-local, got %d", dlRes.StatusCode)
	}

	// 3. Gemini unary proxy dispatches openai-responses cleanly
	gRes, err := http.Post(ts.URL+"/v1beta/models/gpt-5.4:generateContent", "application/json", strings.NewReader(`{
		"contents":[{"role":"user","parts":[{"text":"Ping"}]}]
	}`))
	if err != nil {
		t.Fatalf("responses proxy: %v", err)
	}
	defer gRes.Body.Close()
	if gRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 from responses proxy, got %d", gRes.StatusCode)
	}
}

func TestURLBuildersAndGeminiPathParsing(t *testing.T) {
	// Fireworks-style model IDs containing "models/" must parse intact
	m, act, ok := parseGeminiActionPath("/v1beta/models/accounts/fireworks/models/deepseek-v3:streamGenerateContent")
	if !ok || m != "accounts/fireworks/models/deepseek-v3" || act != "streamGenerateContent" {
		t.Fatalf("parseGeminiActionPath fireworks = (%q, %q, %v)", m, act, ok)
	}
	m, act, ok = parseGeminiActionPath("/models/prefix/v1beta/models/accounts/fireworks/models/deepseek-v3:generateContent")
	if !ok || m != "accounts/fireworks/models/deepseek-v3" || act != "generateContent" {
		t.Fatalf("parseGeminiActionPath prefixed fireworks = (%q, %q, %v)", m, act, ok)
	}

	// Presets with non-/v1 API paths (Google AI Studio /v1beta/openai, Z.ai /api/paas/v4)
	cases := []struct {
		base       string
		wantChat   string
		wantModels string
	}{
		{"https://generativelanguage.googleapis.com/v1beta/openai", "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions", "https://generativelanguage.googleapis.com/v1beta/openai/models"},
		{"https://api.z.ai/api/paas/v4", "https://api.z.ai/api/paas/v4/chat/completions", "https://api.z.ai/api/paas/v4/models"},
		{"https://api.openai.com/v1", "https://api.openai.com/v1/chat/completions", "https://api.openai.com/v1/models"},
		{"https://custom.example.com", "https://custom.example.com/v1/chat/completions", "https://custom.example.com/v1/models"},
	}
	for _, tc := range cases {
		if got := buildOpenAIChatURL(tc.base); got != tc.wantChat {
			t.Fatalf("buildOpenAIChatURL(%q) = %q, want %q", tc.base, got, tc.wantChat)
		}
		if got := buildModelsListURL(tc.base); got != tc.wantModels {
			t.Fatalf("buildModelsListURL(%q) = %q, want %q", tc.base, got, tc.wantModels)
		}
	}
}
