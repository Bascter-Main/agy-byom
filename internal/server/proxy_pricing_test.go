package server

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"agy-byom/internal/config"
	"agy-byom/internal/telemetry"
)

func TestProxyEstimatedCost(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pricing *config.ModelPricingConfig
		status  int
		want    float64
	}{
		{"configured pricing", &config.ModelPricingConfig{InputPerM: 2, OutputPerM: 4, CacheReadPerM: 0.5}, 200, 0.0018},
		{"without pricing", nil, 200, 0},
		{"failed upstream", &config.ModelPricingConfig{InputPerM: 2, OutputPerM: 4, CacheReadPerM: 0.5}, 400, 0},
		{"overflow", &config.ModelPricingConfig{InputPerM: 1e308}, 200, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.status != 200 {
					http.Error(w, "upstream error", tc.status)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":"ok","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1000,"completion_tokens":100,"prompt_tokens_details":{"cached_tokens":400}}}`)
			}))
			defer upstream.Close()
			dir := t.TempDir()
			store, err := config.NewStore(filepath.Join(dir, "config.json"))
			if err != nil {
				t.Fatal(err)
			}
			cfg := store.Get()
			cfg.Providers = []config.ProviderConfig{{ID: "p", Name: "P", Enabled: true, API: "openai-compatible", BaseURL: upstream.URL, AuthType: "none", Models: []config.ModelConfig{{ID: "m", Alias: "m", Enabled: true, Pricing: tc.pricing}}}}
			cfg.Routing.FallbackEnabled = false
			cfg.Guardrails.MaxRetries = 0
			if err := store.Save(cfg); err != nil {
				t.Fatal(err)
			}
			metrics := telemetry.NewStore(filepath.Join(dir, "data"))
			srv := New(store, metrics)
			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1beta/models/m:generateContent", strings.NewReader(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)))
			if (rec.Code < 400) != (tc.status < 400) {
				t.Fatalf("proxy status=%d body=%s", rec.Code, rec.Body.String())
			}
			sum := metrics.Summary(1)
			if len(sum.RecentRequests) != 1 {
				t.Fatalf("requests=%d", len(sum.RecentRequests))
			}
			data, err := json.Marshal(sum.RecentRequests[0])
			if err != nil {
				t.Fatal(err)
			}
			var event struct {
				Cost *float64 `json:"estimatedCostUsd"`
			}
			if err := json.Unmarshal(data, &event); err != nil {
				t.Fatal(err)
			}
			if event.Cost == nil {
				t.Fatalf("missing estimate in %s", data)
			}
			if math.Abs(*event.Cost-tc.want) > 1e-12 {
				t.Fatalf("cost=%v want=%v", *event.Cost, tc.want)
			}
		})
	}
}
