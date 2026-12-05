package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agy-byom/internal/config"
	"agy-byom/internal/telemetry"
)

// --- helpers ---

// cliEnv isolates HOME / config dir / Antigravity settings so a CLI test never
// touches the user's real vault, plugin or settings.
func cliEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	isolateSyncCommandEnvironment(t, dir)
	return dir
}

// runCLI runs a command, returning stdout, stderr and the error (captureSync
// CommandOutput fails the test on error, which these cases need to inspect).
func runCLI(t *testing.T, run func() error) (string, string, error) {
	t.Helper()
	oldOut, oldErr := os.Stdout, os.Stderr
	outFile, err := os.CreateTemp(t.TempDir(), "stdout-*")
	if err != nil {
		t.Fatal(err)
	}
	errFile, err := os.CreateTemp(t.TempDir(), "stderr-*")
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout, os.Stderr = outFile, errFile
	runErr := run()
	os.Stdout, os.Stderr = oldOut, oldErr
	read := func(f *os.File) string {
		_, _ = f.Seek(0, io.SeekStart)
		b, _ := io.ReadAll(f)
		_ = f.Close()
		return string(b)
	}
	return read(outFile), read(errFile), runErr
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func closedGatewayPort(t *testing.T) int {
	t.Helper()
	// A port nothing listens on: bind, note it, close.
	return freePort(t)
}

func writeVault(t *testing.T, home string, port int, mutate func(*config.Config)) string {
	t.Helper()
	cfgPath := filepath.Join(home, "config.json")
	store, err := config.NewStore(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Get()
	cfg.Server.Host = "127.0.0.1"
	cfg.Server.Port = port
	cfg.Antigravity.SettingsPath = filepath.Join(home, "antigravity-settings.json")
	cfg.Antigravity.IDESettingsPath = filepath.Join(home, "ide-settings.json")
	cfg.Antigravity.HubSettingsPath = filepath.Join(home, "hub-settings.json")
	if mutate != nil {
		mutate(&cfg)
	}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	return cfgPath
}

func localProvider(id string, models ...string) config.ProviderConfig {
	p := config.ProviderConfig{
		ID: id, Name: id, Enabled: true, API: "openai-compatible",
		BaseURL: "http://127.0.0.1:11434/v1", AuthType: "none", Source: "local",
	}
	for _, m := range models {
		p.Models = append(p.Models, config.ModelConfig{ID: m, Alias: m, Enabled: true, SupportsTools: true})
	}
	return p
}

// --- serve shutdown ---

func TestServeWaitsForTelemetryFlushBeforeReturning(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	httpServer := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	orig := flushTelemetry
	defer func() { flushTelemetry = orig }()
	var flushed atomic.Bool
	release := make(chan struct{})
	flushTelemetry = func(*telemetry.Store) {
		<-release // a slow flush: the old code returned before this finished
		flushed.Store(true)
	}

	returned := make(chan error, 1)
	go func() {
		returned <- serveUntilSignalled(ctx, httpServer, ln, telemetry.NewStore(""), ln.Addr().String(), "vault.json")
	}()

	// Wait for the listener to accept, then signal shutdown.
	deadline := time.Now().Add(3 * time.Second)
	for {
		resp, gerr := http.Get("http://" + ln.Addr().String() + "/")
		if gerr == nil {
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never came up: %v", gerr)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()

	select {
	case err := <-returned:
		t.Fatalf("serveUntilSignalled returned before the flush finished (err=%v)", err)
	case <-time.After(150 * time.Millisecond):
	}
	if flushed.Load() {
		t.Fatal("flush completed but the test still observed an early return")
	}
	close(release)
	select {
	case err := <-returned:
		if err != nil {
			t.Fatalf("serveUntilSignalled: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serveUntilSignalled never returned after the flush")
	}
	if !flushed.Load() {
		t.Fatal("telemetry flush was skipped on shutdown")
	}
}

// --- status ---

func TestStatusAcceptsJSONFlag(t *testing.T) {
	home := cliEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/overview" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"endpoint":"http://127.0.0.1:24180","uptimeSec":12,"inFlight":0,"health":{"breakers":[]},"antigravity":{"inSync":true}}`)
	}))
	defer srv.Close()
	port, _ := strconv.Atoi(strings.TrimPrefix(srv.URL, "http://127.0.0.1:"))
	cfgPath := writeVault(t, home, port, nil)

	for _, args := range [][]string{{"--config", cfgPath, "--json"}, {"--config", cfgPath}} {
		stdout, stderr, err := runCLI(t, func() error { return cmdStatus(args) })
		if err != nil {
			t.Fatalf("status %v: %v (stderr=%s)", args, err, stderr)
		}
		var out map[string]any
		if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
			t.Fatalf("status %v did not print JSON: %s", args, stdout)
		}
		if out["endpoint"] != "http://127.0.0.1:24180" {
			t.Fatalf("unexpected status payload: %v", out)
		}
	}
}

func TestStatusJSONOfflineReportsJSONError(t *testing.T) {
	home := cliEnv(t)
	cfgPath := writeVault(t, home, closedGatewayPort(t), nil)
	stdout, stderr, err := runCLI(t, func() error { return cmdStatus([]string{"--config", cfgPath, "--json"}) })
	if err == nil {
		t.Fatal("status --json against an offline gateway must fail")
	}
	if !errors.Is(err, errSilent) {
		t.Fatalf("expected errSilent so main prints no second error line, got %v", err)
	}
	if stderr != "" {
		t.Fatalf("stderr must stay empty under --json, got %q", stderr)
	}
	var out map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("offline status did not print JSON: %s", stdout)
	}
	if out["ok"] != false || !strings.Contains(fmt.Sprint(out["error"]), "offline") {
		t.Fatalf("unexpected offline payload: %v", out)
	}
}

// --- test-tools ---

func TestTestToolsJSONErrorExitsNonZero(t *testing.T) {
	home := cliEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":false,"error":"provider not found"}`)
	}))
	defer srv.Close()
	port, _ := strconv.Atoi(strings.TrimPrefix(srv.URL, "http://127.0.0.1:"))
	cfgPath := writeVault(t, home, port, nil)

	stdout, stderr, err := runCLI(t, func() error {
		return cmdTestTools([]string{"--config", cfgPath, "--provider", "nonexistent", "--json"})
	})
	if err == nil {
		t.Fatal("test-tools --json must exit non-zero when the probe fails")
	}
	if !errors.Is(err, errSilent) || stderr != "" {
		t.Fatalf("expected a silent JSON failure, got err=%v stderr=%q", err, stderr)
	}
	var out map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("stdout is not one JSON object: %s", stdout)
	}
	if out["ok"] != false || out["error"] != "provider not found" {
		t.Fatalf("gateway error payload was not preserved: %v", out)
	}
}

func TestTestToolsJSONOfflineEmitsJSON(t *testing.T) {
	home := cliEnv(t)
	cfgPath := writeVault(t, home, closedGatewayPort(t), nil)
	stdout, stderr, err := runCLI(t, func() error {
		return cmdTestTools([]string{"--config", cfgPath, "--provider", "p1", "--json"})
	})
	if err == nil || !errors.Is(err, errSilent) {
		t.Fatalf("expected silent non-zero exit, got %v", err)
	}
	if stderr != "" {
		t.Fatalf("--json must not print plain text to stderr: %q", stderr)
	}
	var out map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("offline test-tools did not print JSON: %s", stdout)
	}
	if out["ok"] != false || !strings.Contains(fmt.Sprint(out["error"]), "offline") {
		t.Fatalf("unexpected offline payload: %v", out)
	}
}

func TestTestToolsJSONNonJSONBody(t *testing.T) {
	home := cliEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, "<html>bad gateway</html>")
	}))
	defer srv.Close()
	port, _ := strconv.Atoi(strings.TrimPrefix(srv.URL, "http://127.0.0.1:"))
	cfgPath := writeVault(t, home, port, nil)
	stdout, _, err := runCLI(t, func() error {
		return cmdTestTools([]string{"--config", cfgPath, "--provider", "p1", "--json"})
	})
	if err == nil {
		t.Fatal("non-JSON gateway answer must fail")
	}
	var out map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("stdout is not one JSON object: %s", stdout)
	}
	if !strings.Contains(fmt.Sprint(out["error"]), "502") {
		t.Fatalf("error should mention the HTTP status: %v", out)
	}
}

func TestTestToolsSuccessStillPassesThrough(t *testing.T) {
	home := cliEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true,"providerId":"p1","modelId":"m1","latencyMs":42,"toolName":"ping"}`)
	}))
	defer srv.Close()
	port, _ := strconv.Atoi(strings.TrimPrefix(srv.URL, "http://127.0.0.1:"))
	cfgPath := writeVault(t, home, port, nil)
	stdout, _, err := runCLI(t, func() error {
		return cmdTestTools([]string{"--config", cfgPath, "--provider", "p1", "--json"})
	})
	if err != nil {
		t.Fatalf("successful probe failed: %v", err)
	}
	var out map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil || out["ok"] != true {
		t.Fatalf("success payload changed: %s (%v)", stdout, jerr)
	}
}

// --- chatgpt CLI parsing ---

func TestChatGPTHelpForms(t *testing.T) {
	cliEnv(t)
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}, {}, {"--json"}, {"status", "--help"}} {
		stdout, _, err := runCLI(t, func() error { return cmdChatGPT(args) })
		if err != nil {
			t.Fatalf("chatgpt %v: %v", args, err)
		}
		if !strings.Contains(stdout, "Usage: agy-byom chatgpt") {
			t.Fatalf("chatgpt %v did not print usage: %s", args, stdout)
		}
	}
}

func TestChatGPTFlagsAfterPositionalArgs(t *testing.T) {
	home := cliEnv(t)
	cfgPath := writeVault(t, home, closedGatewayPort(t), nil)
	stdout, _, err := runCLI(t, func() error {
		return cmdChatGPT([]string{"--config", cfgPath, "status", "--json"})
	})
	if err != nil {
		t.Fatalf("chatgpt status --json: %v", err)
	}
	var out map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("trailing --json was ignored: %s", stdout)
	}
	if _, has := out["accounts"]; !has {
		t.Fatalf("unexpected status payload: %v", out)
	}

	// A flag before the subcommand still works.
	stdout, _, err = runCLI(t, func() error {
		return cmdChatGPT([]string{"--json", "--config", cfgPath, "status"})
	})
	if err != nil {
		t.Fatalf("chatgpt --json status: %v", err)
	}
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("leading --json was ignored: %s", stdout)
	}

	// Positional account id with a trailing flag.
	_, _, err = runCLI(t, func() error {
		return cmdChatGPT([]string{"--config", cfgPath, "enable", "acc-1", "--json"})
	})
	if err == nil || strings.Contains(fmt.Sprint(err), "unknown") {
		t.Fatalf("enable acc-1 --json must reach the account lookup, got %v", err)
	}
	if !strings.Contains(fmt.Sprint(err), "acc-1") {
		t.Fatalf("positional account id was lost: %v", err)
	}
}

func TestSplitFlagArgs(t *testing.T) {
	fs := flag.NewFlagSet("chatgpt", flag.ContinueOnError)
	fs.Bool("json", false, "")
	fs.String("account", "", "")
	fs.String("mode", "codex", "")
	flags, pos := splitFlagArgs(fs, []string{"enable", "acc-1", "--json", "--account", "acc-2", "--mode=codex", "extra"})
	if strings.Join(pos, ",") != "enable,acc-1,extra" {
		t.Fatalf("positional = %v", pos)
	}
	if strings.Join(flags, ",") != "--json,--account,acc-2,--mode=codex" {
		t.Fatalf("flags = %v", flags)
	}
	if err := fs.Parse(append(flags, pos...)); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if fs.Args()[0] != "enable" {
		t.Fatalf("subcommand lost: %v", fs.Args())
	}
}

// --- model merge on chatgpt models --add ---

func TestMergeChatGPTModelsPreservesUserCuration(t *testing.T) {
	existing := &config.ProviderConfig{ID: "chatgpt-sub", Models: []config.ModelConfig{
		{ID: "gpt-a", Alias: "my-a", Name: "My A", Enabled: false, Roles: []string{"executor"}, Tags: []string{"fast"}, Priority: 3,
			Thinking: config.ThinkingConfig{DefaultLevel: "high"}, ContextWindow: 1000, MaxTokens: 1000, DefaultMaxOut: 512},
		{ID: "gpt-old", Alias: "old", Enabled: true, Roles: []string{"orchestrator"}},
	}}
	fetched := []config.ModelConfig{
		{ID: "gpt-a", Alias: "gpt-a", Name: "GPT A", Enabled: true, ContextWindow: 400000, MaxTokens: 128000,
			Thinking: config.ThinkingConfig{Efforts: []string{"low", "medium", "high"}, DefaultLevel: "medium"}},
		{ID: "gpt-b", Alias: "gpt-b", Enabled: true},
	}
	got := mergeChatGPTModels(fetched, existing)
	if len(got) != 3 {
		t.Fatalf("expected fetched + retained models, got %d: %+v", len(got), got)
	}
	a := got[0]
	if a.Enabled || a.Alias != "my-a" || a.Name != "My A" || strings.Join(a.Roles, ",") != "executor" ||
		strings.Join(a.Tags, ",") != "fast" || a.Priority != 3 || a.Thinking.DefaultLevel != "high" {
		t.Fatalf("user curation was overwritten: %+v", a)
	}
	if a.ContextWindow != 400000 || a.MaxTokens != 128000 {
		t.Fatalf("upstream metadata was not refreshed: %+v", a)
	}
	if got[2].ID != "gpt-old" || !got[2].Enabled || strings.Join(got[2].Roles, ",") != "orchestrator" {
		t.Fatalf("model missing upstream was dropped: %+v", got[2])
	}

	// An effort upstream no longer offers must not be kept.
	existing.Models[0].Thinking.DefaultLevel = "xhigh"
	got = mergeChatGPTModels(fetched, existing)
	if got[0].Thinking.DefaultLevel != "medium" {
		t.Fatalf("stale effort kept: %+v", got[0].Thinking)
	}

	// No existing provider: fetched models pass through unchanged.
	if got := mergeChatGPTModels(fetched, nil); len(got) != 2 || got[0].Alias != "gpt-a" {
		t.Fatalf("nil existing changed the fetched list: %+v", got)
	}
}

// --- reload notification ---

func TestNotifyGatewayReloadPostsJSON(t *testing.T) {
	var gotPath, gotMethod, gotCT, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod, gotCT = r.URL.Path, r.Method, r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = io.WriteString(w, `{"ok":true,"configPath":"/vault/config.json"}`)
	}))
	defer srv.Close()
	cfg := config.DefaultConfig()
	cfg.Server.Host, cfg.Server.Port = "127.0.0.1", portOf(t, srv.URL)
	_, stderr, _ := runCLI(t, func() error { notifyGatewayReload(cfg); return nil })
	if gotPath != "/api/v1/reload" || gotMethod != http.MethodPost || gotCT != "application/json" || gotBody != "{}" {
		t.Fatalf("reload request = %s %s ct=%q body=%q", gotMethod, gotPath, gotCT, gotBody)
	}
	if stderr != "" {
		t.Fatalf("successful reload must be silent, got %q", stderr)
	}
}

func TestNotifyGatewayReloadOfflineIsNoOp(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Server.Host, cfg.Server.Port = "127.0.0.1", closedGatewayPort(t)
	_, stderr, _ := runCLI(t, func() error { notifyGatewayReload(cfg); return nil })
	if stderr != "" {
		t.Fatalf("offline gateway must be a no-op, got %q", stderr)
	}
}

func TestNotifyGatewayReloadNon2xxWarns(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"ok":false,"error":"unknown route"}`)
	}))
	defer srv.Close()
	cfg := config.DefaultConfig()
	cfg.Server.Host, cfg.Server.Port = "127.0.0.1", portOf(t, srv.URL)
	_, stderr, _ := runCLI(t, func() error { notifyGatewayReload(cfg); return nil })
	if !strings.Contains(stderr, "404") || !strings.Contains(stderr, "unknown route") || !strings.Contains(stderr, "Restart") {
		t.Fatalf("expected an actionable warning, got %q", stderr)
	}
}

func TestAddProviderNotifiesRunningGateway(t *testing.T) {
	home := cliEnv(t)
	var reloaded atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/reload" {
			reloaded.Add(1)
			_, _ = io.WriteString(w, `{"ok":true}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	cfgPath := writeVault(t, home, portOf(t, srv.URL), nil)
	_, _, err := runCLI(t, func() error {
		return cmdAddProvider([]string{"--config", cfgPath, "--preset", "ollama", "--json"})
	})
	if err != nil {
		t.Fatalf("add-provider: %v", err)
	}
	if reloaded.Load() != 1 {
		t.Fatalf("add-provider did not ask the gateway to reload (count=%d)", reloaded.Load())
	}
	store, _ := config.NewStore(cfgPath)
	if len(store.Get().Providers) != 1 {
		t.Fatal("provider was not saved")
	}
}

func portOf(t *testing.T, url string) int {
	t.Helper()
	_, p, err := net.SplitHostPort(strings.TrimPrefix(url, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(p)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
