package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"agy-byom/internal/antigravity"
	"agy-byom/internal/config"
)

// protectAdminAPI blocks DNS rebinding (Host check), cross-site browser requests
// (Origin + Sec-Fetch-Site + Content-Type checks), while permitting same-origin
// Web UI calls and non-browser loopback CLI/MCP clients.
func (s *Server) protectAdminAPI(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isAllowedLoopbackHost(r.Host) {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "non-loopback Host header blocked for security",
			})
			return
		}
		if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "cross-site admin API request blocked for security",
			})
			return
		}
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" && !isLoopbackOrigin(origin) {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "cross-origin admin API request blocked for security",
			})
			return
		}
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete {
			ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
			if ct != "" && !strings.HasPrefix(ct, "application/json") {
				writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{
					"error": "Content-Type must be application/json",
				})
				return
			}
		}
		next(w, r)
	}
}

func isAllowedLoopbackHost(hostHeader string) bool {
	raw := strings.TrimSpace(hostHeader)
	if raw == "" {
		return false
	}
	host := raw
	if h, _, err := net.SplitHostPort(raw); err == nil {
		host = h
	} else if strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]") {
		host = strings.TrimSuffix(strings.TrimPrefix(raw, "["), "]")
	}
	return isLoopbackHostname(host)
}

func isLoopbackOrigin(origin string) bool {
	l := strings.ToLower(origin)
	return strings.HasPrefix(l, "http://127.0.0.1:") ||
		strings.HasPrefix(l, "http://localhost:") ||
		strings.HasPrefix(l, "http://[::1]:") ||
		l == "http://127.0.0.1" ||
		l == "http://localhost" ||
		l == "http://[::1]"
}

func (s *Server) handleOverview(w http.ResponseWriter, _ *http.Request) {
	cfg := s.store.Get()
	providerIDs := make([]string, 0, len(cfg.Providers))
	type modelBadge struct {
		Ref           string   `json:"ref"`
		Alias         string   `json:"alias"`
		Name          string   `json:"name"`
		ProviderID    string   `json:"providerId"`
		ProviderName  string   `json:"providerName"`
		Enabled       bool     `json:"enabled"`
		Inputs        []string `json:"inputs"`
		ContextWindow int      `json:"contextWindow"`
		MaxTokens     int      `json:"maxTokens"`
		Tags          []string `json:"tags"`
	}
	models := make([]modelBadge, 0)
	for _, p := range cfg.Providers {
		providerIDs = append(providerIDs, p.ID)
		for _, m := range p.Models {
			models = append(models, modelBadge{
				Ref:           p.ID + "/" + m.ID,
				Alias:         m.Alias,
				Name:          m.Name,
				ProviderID:    p.ID,
				ProviderName:  p.Name,
				Enabled:       p.Enabled && m.Enabled,
				Inputs:        m.Inputs,
				ContextWindow: m.ContextWindow,
				MaxTokens:     m.MaxTokens,
				Tags:          m.Tags,
			})
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"version":     "1.0.0",
		"uptimeSec":   int64(time.Since(s.startedAt).Seconds()),
		"endpoint":    antigravity.EndpointBase(cfg),
		"configPath":  s.store.Path(),
		"inFlight":    s.guard.InFlight(),
		"health":      s.guard.Snapshot(providerIDs),
		"models":      models,
		"routing":     cfg.Routing,
		"guardrails":  cfg.Guardrails,
		"antigravity": antigravity.GetSyncStatus(cfg),
		"summary":     s.telemetry.Summary(60),
	})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, _ *http.Request) {
	// SecretString.MarshalJSON automatically masks all API keys!
	cfg := s.store.Get()
	writeJSON(w, http.StatusOK, map[string]any{
		"config":        cfg,
		"configPath":    s.store.Path(),
		"ompModelsPath": config.DefaultOMPModelsPath(),
		"endpoint":      antigravity.EndpointBase(cfg),
	})
}

func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	var incoming config.Config
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&incoming); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	updated, err := s.store.UpdateFromAPI(incoming)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.guard.UpdateConfig(updated.Guardrails)

	syncParam := strings.TrimSpace(r.URL.Query().Get("sync"))
	if syncParam == "1" || strings.EqualFold(syncParam, "true") {
		st, serr := antigravity.ApplySync(updated)
		if serr != nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":          true,
				"config":      updated,
				"synced":      false,
				"syncError":   serr.Error(),
				"antigravity": antigravity.GetSyncStatus(updated),
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":          true,
			"config":      updated,
			"synced":      true,
			"antigravity": st,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"config":      updated,
		"antigravity": antigravity.GetSyncStatus(updated),
	})
}

func (s *Server) handleImportOMP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&body)

	imported, err := config.ImportOMPFile(body.Path)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	cfg := s.store.Get()
	added, updated, totalModels := config.MergeOMPIntoConfig(&cfg, imported)
	if err := s.store.Save(cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	saved := s.store.Get()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"addedProviders":   added,
		"updatedProviders": updated,
		"totalModels":      totalModels,
		"config":           saved,
		"antigravity":      antigravity.GetSyncStatus(saved),
	})
}

type providerActionReq struct {
	ProviderID    string            `json:"providerId"`
	ModelID       string            `json:"modelId"`
	BaseURL       string            `json:"baseUrl"`
	API           string            `json:"api"`
	AuthType      string            `json:"auth"`
	APIKey        string            `json:"apiKey"`
	CustomHeaders map[string]string `json:"customHeaders"`
}

func isMaskedInput(v string) bool {
	return v == "" || strings.Contains(v, "••••") || v == "[REDACTED]"
}

func resolveActionProvider(cfg config.Config, req providerActionReq) (config.ProviderConfig, string, error) {
	var saved *config.ProviderConfig
	for i := range cfg.Providers {
		if cfg.Providers[i].ID == req.ProviderID {
			saved = &cfg.Providers[i]
			break
		}
	}

	// Saved-only lookup (e.g. CLI `doctor` or Overview probe button)
	if strings.TrimSpace(req.BaseURL) == "" {
		if saved == nil {
			return config.ProviderConfig{}, "", errors.New("provider not found")
		}
		modelID := strings.TrimSpace(req.ModelID)
		if modelID == "" && len(saved.Models) > 0 {
			modelID = saved.Models[0].ID
		}
		if err := config.ValidateUpstreamURL(saved.BaseURL, cfg.Server.AllowInsecureLAN); err != nil {
			return config.ProviderConfig{}, "", err
		}
		return *saved, modelID, nil
	}

	api := config.NormalizeAPIType(req.API)
	if api == "" {
		api = "anthropic-messages"
	}
	auth := strings.TrimSpace(req.AuthType)
	if auth == "" {
		if api == "openai-compatible" {
			auth = "bearer"
		} else {
			auth = "apiKey"
		}
	}
	key := req.APIKey
	if isMaskedInput(key) && saved != nil {
		key = saved.APIKey.Expose()
	} else if strings.Contains(key, "••••") || key == "[REDACTED]" {
		return config.ProviderConfig{}, "", errors.New("replace masked API key placeholder with a real key before testing")
	}

	hdrs := make(map[string]string, len(req.CustomHeaders))
	for hk, hv := range req.CustomHeaders {
		if isMaskedInput(hv) && saved != nil {
			if pv, ok := saved.CustomHeaders[hk]; ok {
				hv = pv
			}
		}
		if strings.TrimSpace(hk) != "" {
			hdrs[hk] = hv
		}
	}

	prov := config.ProviderConfig{
		ID:            req.ProviderID,
		BaseURL:       strings.TrimSpace(req.BaseURL),
		API:           api,
		AuthType:      auth,
		APIKey:        config.NewSecret(key),
		CustomHeaders: hdrs,
	}
	if err := config.ValidateUpstreamURL(prov.BaseURL, cfg.Server.AllowInsecureLAN); err != nil {
		return config.ProviderConfig{}, "", err
	}
	return prov, strings.TrimSpace(req.ModelID), nil
}

func buildModelsListURL(baseURL string) string {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	switch {
	case strings.HasSuffix(b, "/chat/completions"):
		return strings.TrimSuffix(b, "/chat/completions") + "/models"
	case strings.HasSuffix(b, "/v1/messages"):
		return strings.TrimSuffix(b, "/messages") + "/models"
	case strings.HasSuffix(b, "/v1"):
		return b + "/models"
	default:
		return b + "/v1/models"
	}
}

func (s *Server) noRedirectClient() http.Client {
	c := *s.httpClient
	c.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return errors.New("redirects are disabled for provider connectivity checks")
	}
	return c
}

func (s *Server) handleDiscoverModels(w http.ResponseWriter, r *http.Request) {
	var req providerActionReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 128*1024)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	cfg := s.store.Get()
	prov, _, err := resolveActionProvider(cfg, req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	endpoint := buildModelsListURL(prov.BaseURL)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if prov.API != "openai-compatible" {
		httpReq.Header.Set("anthropic-version", anthropicVersion)
	}
	applyProviderAuth(httpReq, prov)

	client := s.noRedirectClient()
	resp, err := client.Do(httpReq)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": redactProviderSecrets(err.Error(), prov)})
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 400 {
		msg := redactProviderSecrets(strings.TrimSpace(string(body)), prov)
		if len(msg) > 260 {
			msg = msg[:260]
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": fmt.Sprintf("HTTP %d: %s", resp.StatusCode, msg)})
		return
	}

	type discoveredModel struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	var parsed struct {
		Data []struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
			Name        string `json:"name"`
		} `json:"data"`
		Models []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "upstream /models did not return JSON"})
		return
	}

	seen := map[string]bool{}
	out := make([]discoveredModel, 0, len(parsed.Data)+len(parsed.Models))
	for _, m := range parsed.Data {
		id := strings.TrimSpace(m.ID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		name := strings.TrimSpace(m.DisplayName)
		if name == "" {
			name = strings.TrimSpace(m.Name)
		}
		if name == "" {
			name = id
		}
		out = append(out, discoveredModel{ID: id, Name: name})
	}
	for _, m := range parsed.Models {
		id := strings.TrimSpace(m.ID)
		if id == "" {
			id = strings.TrimSpace(m.Name)
		}
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		name := strings.TrimSpace(m.Name)
		if name == "" {
			name = id
		}
		out = append(out, discoveredModel{ID: id, Name: name})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"endpoint": endpoint,
		"models":   out,
	})
}

func (s *Server) handleTestProvider(w http.ResponseWriter, r *http.Request) {
	var req providerActionReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 128*1024)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	cfg := s.store.Get()
	prov, modelID, err := resolveActionProvider(cfg, req)
	if err != nil {
		status := http.StatusBadRequest
		if err.Error() == "provider not found" {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	if modelID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "add or select at least one model ID before probing"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	start := time.Now()
	var testPayload map[string]any
	var endpoint string
	provCopy := prov
	if prov.API == "openai-compatible" {
		endpoint = buildOpenAIChatURL(prov.BaseURL)
		testPayload = map[string]any{
			"model":                 modelID,
			"max_completion_tokens": 32,
			"messages": []map[string]any{{
				"role":    "user",
				"content": "Reply with exactly: OK",
			}},
		}
		if provCopy.AuthType == "" || provCopy.AuthType == "apiKey" {
			provCopy.AuthType = "bearer"
		}
	} else {
		endpoint = buildAnthropicMessagesURL(prov.BaseURL)
		testPayload = map[string]any{
			"model":      modelID,
			"max_tokens": 32,
			"messages": []map[string]any{{
				"role":    "user",
				"content": "Reply with exactly: OK",
			}},
		}
	}
	b, _ := json.Marshal(testPayload)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if prov.API != "openai-compatible" {
		httpReq.Header.Set("anthropic-version", anthropicVersion)
	}
	applyProviderAuth(httpReq, provCopy)

	testClient := s.noRedirectClient()
	resp, err := testClient.Do(httpReq)
	latencyMs := time.Since(start).Milliseconds()
	if err != nil {
		safeErr := redactProviderSecrets(err.Error(), provCopy)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         false,
			"providerId": prov.ID,
			"modelId":    modelID,
			"latencyMs":  latencyMs,
			"error":      safeErr,
		})
		return
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 16384))
	if resp.StatusCode >= 400 {
		msg := redactProviderSecrets(strings.TrimSpace(string(respBody)), provCopy)
		if len(msg) > 300 {
			msg = msg[:300]
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         false,
			"providerId": prov.ID,
			"modelId":    modelID,
			"statusCode": resp.StatusCode,
			"latencyMs":  latencyMs,
			"error":      fmt.Sprintf("HTTP %d: %s", resp.StatusCode, msg),
		})
		return
	}

	var parsed struct {
		ID    string `json:"id"`
		Model string `json:"model"`
		Usage struct {
			InputTokens      int `json:"input_tokens"`
			OutputTokens     int `json:"output_tokens"`
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	_ = json.Unmarshal(respBody, &parsed)
	inTok := parsed.Usage.InputTokens
	if inTok == 0 {
		inTok = parsed.Usage.PromptTokens
	}
	outTok := parsed.Usage.OutputTokens
	if outTok == 0 {
		outTok = parsed.Usage.CompletionTokens
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"providerId":   prov.ID,
		"modelId":      modelID,
		"statusCode":   resp.StatusCode,
		"latencyMs":    latencyMs,
		"responseId":   parsed.ID,
		"inputTokens":  inTok,
		"outputTokens": outTok,
	})
}

func (s *Server) handleAntigravitySync(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Action string `json:"action"` // "apply" or "remove"
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&body)

	cfg := s.store.Get()
	var st antigravity.SyncStatus
	var err error
	if body.Action == "remove" {
		st, err = antigravity.RemoveSync(cfg)
	} else {
		st, err = antigravity.ApplySync(cfg)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"antigravity": st,
	})
}

func (s *Server) handleLiveEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming unsupported"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch, unsub := s.telemetry.Subscribe()
	defer unsub()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	_, _ = io.WriteString(w, ": connected\n\n")
	flusher.Flush()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev, open := <-ch:
			if !open {
				return
			}
			b, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(w, "event: request\ndata: %s\n\n", b)
			flusher.Flush()
		case <-ticker.C:
			_, _ = io.WriteString(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) handleResetMetrics(w http.ResponseWriter, _ *http.Request) {
	s.telemetry.Reset()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleResetBreaker(w http.ResponseWriter, _ *http.Request) {
	s.guard.ResetAll()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
