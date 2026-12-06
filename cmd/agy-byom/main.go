package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"agy-byom/internal/antigravity"
	"agy-byom/internal/auth"
	"agy-byom/internal/config"
	byomplugin "agy-byom/internal/plugin"
	"agy-byom/internal/server"
	"agy-byom/internal/telemetry"
	"agy-byom/internal/version"
)

// errSilent marks a failure the command already reported itself (e.g. as a
// JSON error object under --json). main() exits non-zero without printing a
// second, plain-text "Error:" line that would corrupt the JSON stream.
var errSilent = errors.New("command failed (already reported)")

// printCLIErrorJSON writes a machine-readable failure for --json callers.
func printCLIErrorJSON(msg string) {
	b, _ := json.MarshalIndent(map[string]any{"ok": false, "error": msg}, "", "  ")
	fmt.Println(string(b))
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(0)
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "serve":
		err = cmdServe(args)
	case "add-provider":
		err = cmdAddProvider(args)
	case "detect-local":
		err = cmdDetectLocal(args)
	case "test-tools":
		err = cmdTestTools(args)
	case "chatgpt":
		err = cmdChatGPT(args)
	case "sync-antigravity":
		err = cmdSyncAntigravity(args)
	case "status":
		err = cmdStatus(args)
	case "doctor":
		err = cmdDoctor(args)
	case "install":
		err = cmdInstall(args)
	case "uninstall":
		err = cmdUninstall(args)
	case "install-plugin":
		err = cmdInstallPlugin(args)
	case "agy":
		err = cmdLaunchAgy(args)
	case "mcp":
		err = cmdMCP(args)
	case "hook":
		err = cmdHook(args)
	case "version", "-v", "--version":
		fmt.Printf("agy-byom v%s\n", version.Version)
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", cmd)
		printUsage()
		os.Exit(2)
	}

	if err != nil {
		if !errors.Is(err, errSilent) {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		}
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Printf(`agy-byom v%s — Local BYOM / BYOK Gateway & Studio for Google Antigravity

Usage:
  agy-byom serve [--port 24180] [--config path]      Start loopback gateway (UI: BYOM Studio plugin)
  agy-byom add-provider [flags]                      Add or update a provider & model (great for scripts/agents)
  agy-byom detect-local [--add] [--sync] [--json]    Detect local Ollama / LM Studio / vLLM / llama.cpp runtimes
  agy-byom test-tools --provider <id> [--model id]   Verify tool-calling compatibility for a provider model
  agy-byom chatgpt <login|import-codex|status|models|pool|enable|disable|reset-cooldown|use|logout>  Manage ChatGPT accounts, pool & models
  agy-byom agy [--model <alias>] [agy args...]       Launch an isolated agy CLI session routed via agy-byom
  agy-byom sync-antigravity [--remove] [--unlock-orchestrator]  Sync models; optionally enable BYOM Orchestrator mode
  agy-byom status [--json]                                      Show live gateway status & metrics (JSON)
  agy-byom doctor [--json]                                      Verify vault security, plugin version, Antigravity sync & live upstreams
  agy-byom install [--sync] [--unlock-orchestrator]             Install background service, refresh the Studio plugin & optionally enable Orchestrator mode
  agy-byom install-plugin [--source ./plugin]        Install BYOM Studio plugin (Sidecar UI, MCP, Rules, Skill)
  agy-byom uninstall [--keep-settings] [--purge]     Remove service (--purge also deletes vault, metrics & plugin)
  agy-byom mcp                                       Run stdio MCP telemetry server for Antigravity
`, version.Version)
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	cfgPath := fs.String("config", "", "Path to config.json vault")
	portFlag := fs.Int("port", 0, "Override listen port on 127.0.0.1")
	_ = fs.Parse(args)

	store, err := config.NewStore(*cfgPath)
	if err != nil {
		return err
	}

	cfg := store.Get()
	if *portFlag > 0 {
		cfg.Server.Port = *portFlag
		if err := store.Save(cfg); err != nil {
			return fmt.Errorf("apply --port %d: %w", *portFlag, err)
		}
	}

	dataDir, err := config.DefaultDataDir()
	if err != nil {
		return err
	}
	tel := telemetry.NewStore(dataDir)
	srv := server.New(store, tel)

	addr := srv.ListenAddr()
	tlsCfg, _, tlsErr := server.LoadDualTLSConfig(filepath.Dir(store.Path()))
	if tlsErr != nil {
		fmt.Fprintf(os.Stderr, "! Warning: local TLS setup skipped (%v); HTTP-only mode\n", tlsErr)
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	dualLn := server.WrapDualListener(ln, tlsCfg)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return serveUntilSignalled(ctx, httpServerFor(srv, cfg, addr, tlsCfg), dualLn, tel, addr, store.Path())
}

// flushTelemetry is the shutdown flush seam: tests replace it to observe that
// cmdServe waits for the flush before returning.
var flushTelemetry = func(tel *telemetry.Store) { tel.Flush() }

func httpServerFor(srv *server.Server, cfg config.Config, addr string, tlsCfg *tls.Config) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		TLSConfig:         tlsCfg,
		ReadHeaderTimeout: 15 * time.Second,
		ReadTimeout:       time.Duration(max(30, cfg.Server.ReadTimeoutSec)) * time.Second,
		// WriteTimeout=0 so long SSE streams (/api/v1/events & :streamGenerateContent) are never cut off.
		WriteTimeout: 0,
		IdleTimeout:  120 * time.Second,
	}
}

// serveUntilSignalled runs the HTTP server until ctx is cancelled (SIGINT /
// SIGTERM), then shuts it down and flushes telemetry. Serve returns
// ErrServerClosed as soon as Shutdown *starts*, so the flush must be awaited
// before returning or main() would exit with metrics still in memory.
func serveUntilSignalled(ctx context.Context, httpServer *http.Server, ln net.Listener, tel *telemetry.Store, addr, vaultPath string) error {
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutCtx)
		flushTelemetry(tel)
	}()

	fmt.Printf("agy-byom v%s listening on http://%s\n", version.Version, addr)
	fmt.Printf("  BYOM Studio   : Open the BYOM Studio panel in Antigravity\n")
	fmt.Printf("  Gemini Proxy  : http://%s/v1beta/models\n", addr)
	fmt.Printf("  Config Vault  : %s\n", vaultPath)

	serveErr := httpServer.Serve(ln)
	// Serve returns ErrServerClosed as soon as Shutdown *starts*, so returning
	// here would let main() exit before the telemetry flush finishes. Wait for
	// the shutdown goroutine on the signal path.
	select {
	case <-ctx.Done():
		<-shutdownDone
	default:
	}
	if serveErr != nil && serveErr != http.ErrServerClosed {
		return serveErr
	}
	return nil
}

func cmdSyncAntigravity(args []string) error {
	fs := flag.NewFlagSet("sync-antigravity", flag.ExitOnError)
	cfgPath := fs.String("config", "", "Path to config.json vault")
	remove := fs.Bool("remove", false, "Remove agy-byom entries from settings.json")
	unlock := fs.Bool("unlock-orchestrator", false, "Unlock Orchestrator/Executor mode for tiers whose catalog lacks it (persists to config; =false to disable)")
	_ = fs.Parse(args)

	store, err := config.NewStore(*cfgPath)
	if err != nil {
		return err
	}
	cfg := store.Get()
	if *remove {
		if flagWasSet(fs, "unlock-orchestrator") {
			fmt.Fprintln(os.Stderr, "! Ignoring --unlock-orchestrator because --remove was specified; the setting is unchanged.")
		}
		st, err := antigravity.RemoveSync(cfg)
		if err != nil {
			return err
		}
		fmt.Printf("Removed agy-byom models from %s and %s (Google OAuth untouched).\n", st.SettingsPath, st.Hub.SettingsPath)
		return nil
	}
	if flagWasSet(fs, "unlock-orchestrator") {
		if err := saveUnlockOrchestratorSetting(store, *unlock); err != nil {
			return err
		}
	}
	st, err := antigravity.ApplySync(store.Get())
	if err != nil {
		return err
	}
	fmt.Printf("Synced %d models into %s (backup saved, Google OAuth untouched):\n", len(st.SyncedKeys), st.SettingsPath)
	for _, k := range st.SyncedKeys {
		fmt.Printf("  - %s\n", k)
	}
	if st.Hub.SettingsExists {
		fmt.Printf("Antigravity IDE hub: %d models in %s\n", len(st.Hub.SyncedKeys), st.Hub.SettingsPath)
	}
	return nil
}

func flagWasSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}

func persistUnlockOrchestratorSetting(store *config.Store, enabled bool) error {
	cfg := store.Get()
	cfg.Antigravity.UnlockOrchestrator = enabled
	if err := store.Save(cfg); err != nil {
		return fmt.Errorf("persist unlock-orchestrator setting: %w", err)
	}
	return nil
}

func saveUnlockOrchestratorSetting(store *config.Store, enabled bool) error {
	if err := persistUnlockOrchestratorSetting(store, enabled); err != nil {
		return err
	}
	cfg := store.Get()
	if err := pushUnlockToRunningGateway(cfg, enabled); err != nil {
		fmt.Fprintf(os.Stderr, "! Unlock setting saved locally, but the running gateway could not be updated: %v. It will take effect after the gateway restarts.\n", err)
		return nil
	}
	state := map[bool]string{true: "enabled", false: "disabled"}[enabled]
	fmt.Printf("✓ Orchestrator unlock %s (saved and applied to the running gateway; restart Antigravity to apply).\n", state)
	return nil
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	cfgPath := fs.String("config", "", "Path to config.json vault")
	jsonOut := fs.Bool("json", false, "Emit machine-readable JSON status")
	_ = fs.Parse(args)

	store, err := config.NewStore(*cfgPath)
	if err != nil {
		return err
	}
	base := antigravity.EndpointBase(store.Get())
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(base + "/api/v1/overview")
	if err != nil {
		if *jsonOut {
			printCLIErrorJSON(fmt.Sprintf("gateway offline at %s (start with `agy-byom serve`): %v", base, err))
			return errSilent
		}
		return fmt.Errorf("gateway offline at %s (start with `agy-byom serve`): %w", base, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	var ov map[string]any
	if err := json.Unmarshal(body, &ov); err != nil {
		if *jsonOut {
			printCLIErrorJSON(fmt.Sprintf("gateway at %s returned an unreadable status: %v", base, err))
			return errSilent
		}
		return err
	}
	pretty, _ := json.MarshalIndent(map[string]any{
		"endpoint":    ov["endpoint"],
		"ui":          "BYOM Studio plugin",
		"uptimeSec":   ov["uptimeSec"],
		"inFlight":    ov["inFlight"],
		"health":      ov["health"],
		"antigravity": ov["antigravity"],
	}, "", "  ")
	fmt.Println(string(pretty))
	return nil
}

func cmdDoctor(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ExitOnError)
	cfgPath := fs.String("config", "", "Path to config.json vault")
	jsonOut := fs.Bool("json", false, "Emit machine-readable JSON diagnostics")
	_ = fs.Parse(args)

	store, err := config.NewStore(*cfgPath)
	if err != nil {
		return err
	}
	cfg := store.Get()
	base := antigravity.EndpointBase(cfg)
	valErr := config.ValidateConfig(&cfg)
	dangling := danglingRoutingRefs(cfg)
	plugin := installedPluginStatus()
	st := antigravity.GetSyncStatus(cfg)
	trust := inspectDoctorTrustStore(store.Path())

	// Read-only launchd health on macOS: doctor must be able to tell a
	// supervised LaunchAgent apart from an ephemeral `agy-byom serve`.
	var launchd *antigravity.LaunchAgentStatus
	if runtime.GOOS == "darwin" {
		la := antigravity.GetLaunchAgentStatus()
		launchd = &la
	}

	siwc := auth.NewSIWCManager(auth.DefaultChatGPTAccountsPath(filepath.Dir(store.Path())), nil)
	chatgptAccounts, _ := siwc.List()

	client := &http.Client{Timeout: 3 * time.Second}
	gatewayOnline := false
	if resp, err := client.Get(base + "/healthz"); err == nil {
		resp.Body.Close()
		gatewayOnline = resp.StatusCode == http.StatusOK
	}

	var probes []map[string]any
	probeFailures := 0
	if gatewayOnline {
		for _, p := range cfg.Providers {
			if !p.Enabled || len(p.Models) == 0 {
				continue
			}
			probe := probeProviderModel(base, p.ID, p.Models[0].ID)
			if ok, _ := probe["ok"].(bool); !ok {
				probeFailures++
			}
			probes = append(probes, probe)
		}
	}

	critical := valErr != nil || !gatewayOnline || probeFailures > 0

	if *jsonOut {
		out := map[string]any{
			"version":         version.Version,
			"configPath":      store.Path(),
			"configExists":    store.Exists(),
			"providers":       len(cfg.Providers),
			"validationOk":    valErr == nil,
			"antigravity":     st,
			"plugin":          plugin,
			"chatgptAccounts": chatgptAccounts,
			"trustStore":      trust,
			"gatewayOnline":   gatewayOnline,
			"launchd":         launchd,
			"endpoint":        base,
			"probes":          probes,
			"warnings":        dangling,
			"ok":              !critical,
		}
		if valErr != nil {
			out["validationError"] = valErr.Error()
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(b))
		if critical {
			return errSilent
		}
		return nil
	}

	fmt.Println("agy-byom Doctor Diagnostics")
	fmt.Println("===========================")
	fmt.Printf("[Config Vault]     %s (exists=%v, providers=%d)\n", store.Path(), store.Exists(), len(cfg.Providers))
	if valErr != nil {
		fmt.Printf("  ✗ Validation error: %v\n", valErr)
	} else {
		fmt.Println("  ✓ Security & SSRF validation passed")
	}
	for _, w := range dangling {
		fmt.Printf("  ! %s\n", w)
	}
	if launchd != nil {
		switch {
		case !launchd.PlistExists:
			fmt.Println("[LaunchAgent]      - Not installed (gateway will not survive logout/reboot; run `agy-byom install`)")
		case !launchd.Loaded:
			fmt.Printf("[LaunchAgent]      ✗ Plist at %s but job not loaded (%s)\n", launchd.PlistPath, launchd.PrintError)
		default:
			fmt.Printf("[LaunchAgent]      ✓ %s (pid=%d, runs=%d, lastExit=%d, keepAlive=%v)\n", launchd.State, launchd.PID, launchd.Runs, launchd.LastExitCode, launchd.KeepAlive)
			if !launchd.PlistValid {
				fmt.Printf("  ! Plist failed lint: %s\n", launchd.PlistError)
			}
			if launchd.LogPath != "" {
				fmt.Printf("  Log: %s (%d bytes, no rotation)\n", launchd.LogPath, launchd.LogSizeBytes)
			}
		}
	}
	fmt.Printf("[Antigravity Plugin] %s\n", plugin.Summary())
	fmt.Printf("[ChatGPT OAuth]    %d account(s) saved\n", len(chatgptAccounts))
	fmt.Printf("[Antigravity App]  %s (inSync=%v, synced=%d, pending=%d)\n", st.SettingsPath, st.InSync, len(st.SyncedKeys), len(st.PendingKeys))
	fmt.Printf("[Antigravity Hub]  %s (inSync=%v, synced=%d, pending=%d)\n", st.Hub.SettingsPath, st.Hub.InSync, len(st.Hub.SyncedKeys), len(st.Hub.PendingKeys))
	if st.IDE.Installed {
		fmt.Printf("[Antigravity IDE]  %s (inSync=%v)\n", st.IDE.SettingsPath, st.IDE.InSync)
		if st.IDE.Note != "" {
			fmt.Printf("  ! %s\n", st.IDE.Note)
		}
	} else {
		fmt.Println("[Antigravity IDE]  - Not detected (App 2.0 / CLI integration only)")
	}
	if trust.Checked && trust.Available {
		fmt.Printf("[Trust Store]      bundle=%d certs, keychain=%d certs, keychain-only CAs=%d\n", trust.BundleCerts, trust.KeychainCerts, trust.MissingSubjects)
		for _, s := range trust.MissingSample {
			fmt.Printf("  ! Keychain-only CA not in SSL_CERT_FILE bundle: %s\n", s)
		}
		if trust.Note != "" {
			fmt.Printf("  ! %s\n", trust.Note)
		}
	}

	if gatewayOnline {
		fmt.Printf("[Gateway]          ✓ Running at %s (UI: BYOM Studio plugin)\n", base)
		for _, res := range probes {
			if ok, _ := res["ok"].(bool); ok {
				fmt.Printf("  ✓ Probe %v/%v OK (%vms)\n", res["providerId"], res["modelId"], res["latencyMs"])
			} else {
				fmt.Printf("  ✗ Probe %v/%v FAILED: %v\n", res["providerId"], res["modelId"], res["error"])
			}
		}
	} else {
		fmt.Printf("[Gateway]          ✗ Offline at %s (start with `agy-byom serve` or `agy-byom install`)\n", base)
	}
	if critical {
		return errSilent
	}
	return nil
}

// inspectDoctorTrustStore locates the local TLS bundle the same way the
// gateway does (main.go: `LoadDualTLSConfig(filepath.Dir(store.Path()))`,
// with AGY_BYOM_CONFIG_DIR taking precedence inside config.DefaultConfigDir)
// and runs the read-only macOS Keychain-vs-bundle comparison. Informational
// only: it never affects the doctor exit status.
func inspectDoctorTrustStore(storePath string) antigravity.TrustStoreStatus {
	cfgDir := strings.TrimSpace(os.Getenv("AGY_BYOM_CONFIG_DIR"))
	if cfgDir == "" {
		cfgDir = filepath.Dir(storePath)
	}
	bundle := filepath.Join(antigravity.DefaultCertsDir(cfgDir), "ca-bundle.pem")
	return antigravity.InspectTrustStoreGap(bundle)
}

// probeProviderModel asks the running gateway to probe one model and always
// returns a result object: a transport error, a non-2xx status or a non-JSON
// body becomes {ok:false,error:...} instead of a nil entry in the report.
func probeProviderModel(base, providerID, modelID string) map[string]any {
	out := map[string]any{"providerId": providerID, "modelId": modelID, "ok": false}
	payload := fmt.Sprintf(`{"providerId":%q,"modelId":%q}`, providerID, modelID)
	tClient := &http.Client{Timeout: 25 * time.Second}
	resp, err := tClient.Post(base+"/api/v1/providers/test", "application/json", strings.NewReader(payload))
	if err != nil {
		out["error"] = err.Error()
		return out
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var res map[string]any
	if err := json.Unmarshal(raw, &res); err != nil || res == nil {
		out["error"] = fmt.Sprintf("gateway returned HTTP %d with a non-JSON probe response", resp.StatusCode)
		return out
	}
	for k, v := range res {
		out[k] = v
	}
	out["providerId"] = providerID
	out["modelId"] = modelID
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		out["ok"] = false
		if _, has := out["error"]; !has {
			out["error"] = fmt.Sprintf("gateway returned HTTP %d", resp.StatusCode)
		}
	}
	return out
}

// danglingRoutingRefs lists routing settings that point at a provider or model
// the vault no longer has. These are silently skipped by the router, so a stale
// fallbackOrder entry looks like a working config while every fallback fails.
func danglingRoutingRefs(cfg config.Config) []string {
	providers := make(map[string]config.ProviderConfig, len(cfg.Providers))
	aliases := make(map[string]bool)
	modelIDs := make(map[string]bool)
	for _, p := range cfg.Providers {
		providers[strings.ToLower(p.ID)] = p
		for _, m := range p.Models {
			modelIDs[strings.ToLower(m.ID)] = true
			if a := strings.TrimSpace(m.Alias); a != "" {
				aliases[strings.ToLower(a)] = true
			}
		}
	}
	resolves := func(ref string) bool {
		r := strings.ToLower(strings.TrimSpace(ref))
		r = strings.TrimPrefix(r, "models/")
		if r == "" {
			return false
		}
		if aliases[r] || modelIDs[r] {
			return true
		}
		idx := strings.IndexByte(r, '/')
		if idx <= 0 {
			return false
		}
		p, ok := providers[r[:idx]]
		if !ok {
			return false
		}
		want := r[idx+1:]
		for _, m := range p.Models {
			if strings.EqualFold(m.ID, want) || strings.EqualFold(strings.TrimSpace(m.Alias), want) {
				return true
			}
		}
		return false
	}

	var out []string
	check := func(field, ref string) {
		if strings.TrimSpace(ref) == "" || resolves(ref) {
			return
		}
		out = append(out, fmt.Sprintf("routing.%s points at %q, which is not a configured provider/model", field, ref))
	}
	check("defaultModel", cfg.Routing.DefaultModel)
	check("backgroundModel", cfg.Routing.BackgroundModel)
	check("multimodalModel", cfg.Routing.MultimodalModel)
	for _, tier := range []string{"flash", "flash_lite", "pro"} {
		check("tierMap."+tier, cfg.Routing.TierMap[tier])
	}
	for k, v := range cfg.Routing.TierMap {
		if k == "flash" || k == "flash_lite" || k == "pro" {
			continue
		}
		check("tierMap."+k, v)
	}
	for i, ref := range cfg.Routing.FallbackOrder {
		check(fmt.Sprintf("fallbackOrder[%d]", i), ref)
	}
	return out
}

// pluginStatus describes the BYOM Studio plugin installed for Antigravity next
// to the copy embedded in this binary, so `doctor` can spot version drift.
type pluginStatus struct {
	Path             string `json:"path"`
	Installed        bool   `json:"installed"`
	InstalledVersion string `json:"installedVersion,omitempty"`
	EmbeddedVersion  string `json:"embeddedVersion,omitempty"`
	UpToDate         bool   `json:"upToDate"`
	Note             string `json:"note,omitempty"`
}

func (p pluginStatus) Summary() string {
	if !p.Installed {
		return fmt.Sprintf("- Not installed at %s (run `agy-byom install-plugin`)", p.Path)
	}
	ver := p.InstalledVersion
	if ver == "" {
		ver = "unknown version"
	}
	if p.UpToDate {
		return fmt.Sprintf("✓ %s (v%s, matches this binary)", p.Path, ver)
	}
	note := p.Note
	if note == "" {
		note = fmt.Sprintf("this binary ships v%s; run `agy-byom install-plugin` to refresh", p.EmbeddedVersion)
	}
	return fmt.Sprintf("! %s (v%s) — %s", p.Path, ver, note)
}

func installedPluginStatus() pluginStatus {
	st := pluginStatus{EmbeddedVersion: embeddedPluginVersion()}
	home, err := os.UserHomeDir()
	if err != nil {
		st.Note = "cannot locate the home directory to check the installed plugin"
		return st
	}
	st.Path = installedPluginDir(home)
	raw, err := os.ReadFile(filepath.Join(st.Path, "plugin.json"))
	if err != nil {
		st.Note = "run `agy-byom install-plugin` to install the BYOM Studio plugin"
		return st
	}
	st.Installed = true
	var doc struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		st.Note = "plugin.json is unreadable; run `agy-byom install-plugin` to reinstall"
		return st
	}
	st.InstalledVersion = strings.TrimSpace(doc.Version)
	st.UpToDate = st.InstalledVersion != "" && st.InstalledVersion == st.EmbeddedVersion
	return st
}

func embeddedPluginVersion() string {
	raw, err := byomplugin.Assets.ReadFile("dist/plugin.json")
	if err != nil {
		return ""
	}
	var doc struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return ""
	}
	return strings.TrimSpace(doc.Version)
}

func installedPluginDir(home string) string {
	return filepath.Join(home, ".gemini", "config", "plugins", "agy-byom")
}

func cmdInstall(args []string) error {
	fs := flag.NewFlagSet("install", flag.ExitOnError)
	syncAgy := fs.Bool("sync", true, "Also install Antigravity desktop hook & sync customModelsConfig")
	unlock := fs.Bool("unlock-orchestrator", false, "Unlock Orchestrator/Executor mode for tiers whose catalog lacks it (persists to config)")
	_ = fs.Parse(args)

	store, storeErr := config.NewStore("")
	unlockRequested := flagWasSet(fs, "unlock-orchestrator")
	if unlockRequested && storeErr != nil {
		return fmt.Errorf("load config vault for --unlock-orchestrator: %w", storeErr)
	}
	if storeErr == nil && !store.Exists() {
		if serr := store.Save(store.Get()); serr != nil {
			if unlockRequested {
				return fmt.Errorf("initialize config vault for --unlock-orchestrator: %w", serr)
			}
		} else {
			fmt.Printf("✓ Initialized 0600 config vault: %s\n", store.Path())
		}
	}
	if unlockRequested {
		if err := persistUnlockOrchestratorSetting(store, *unlock); err != nil {
			return err
		}
		state := map[bool]string{true: "enabled", false: "disabled"}[*unlock]
		fmt.Printf("✓ Orchestrator unlock %s saved locally before service installation.\n", state)
	}

	msg, err := antigravity.InstallService("")
	if err != nil {
		return err
	}
	fmt.Println("✓", msg)

	if *syncAgy && store != nil {
		if st, serr := antigravity.ApplySync(store.Get()); serr == nil {
			fmt.Printf("✓ Antigravity integration active (%d models synced, %s)\n", len(st.SyncedKeys), st.SettingsPath)
		} else {
			fmt.Fprintf(os.Stderr, "! Antigravity sync note: %v\n", serr)
		}
	}
	refreshInstalledPlugin()
	return nil
}

// refreshInstalledPlugin keeps an already-installed BYOM Studio plugin in step
// with this binary. `install` used to leave it alone, so upgrading agy-byom
// silently kept an old sidecar UI and MCP config until install-plugin was run
// by hand. A first-time install is left to `install-plugin` (or the user's
// choice not to use the plugin at all).
func refreshInstalledPlugin() {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	dstDir := installedPluginDir(home)
	if _, err := os.Stat(filepath.Join(dstDir, "plugin.json")); err != nil {
		return
	}
	before := installedPluginStatus().InstalledVersion
	if err := installPluginFrom("", dstDir); err != nil {
		fmt.Fprintf(os.Stderr, "! Antigravity plugin refresh note: %v (run `agy-byom install-plugin` to retry)\n", err)
		return
	}
	after := installedPluginStatus().InstalledVersion
	if before != after {
		fmt.Printf("✓ Refreshed Antigravity plugin v%s → v%s: %s\n", before, after, dstDir)
		return
	}
	fmt.Printf("✓ Antigravity plugin refreshed (v%s): %s\n", after, dstDir)
}

func cmdUninstall(args []string) error {
	fs := flag.NewFlagSet("uninstall", flag.ExitOnError)
	keep := fs.Bool("keep-settings", false, "Keep customModelsConfig in Antigravity settings.json")
	purge := fs.Bool("purge", false, "Delete vault config, telemetry data, and installed Antigravity plugin")
	_ = fs.Parse(args)

	msg, err := antigravity.UninstallService()
	if err != nil {
		return err
	}
	fmt.Println("✓", msg)

	if !*keep {
		if store, err := config.NewStore(""); err == nil {
			if st, rerr := antigravity.RemoveSync(store.Get()); rerr == nil {
				fmt.Printf("✓ Cleaned agy-byom entries from %s\n", st.SettingsPath)
			}
		}
	}

	if *purge {
		if cfgDir, err := config.DefaultConfigDir(); err == nil && cfgDir != "" {
			clean := filepath.Clean(cfgDir)
			if filepath.Base(clean) == "agy-byom" {
				_ = os.RemoveAll(clean)
				fmt.Printf("✓ Purged config & telemetry vault: %s\n", clean)
			} else {
				fmt.Fprintf(os.Stderr, "! Skipped unsafe --purge on non-agy-byom dir %q; remove files manually\n", clean)
			}
		}
		if home, err := os.UserHomeDir(); err == nil {
			plugDir := filepath.Join(home, ".gemini", "config", "plugins", "agy-byom")
			_ = os.RemoveAll(plugDir)
			fmt.Printf("✓ Removed Antigravity plugin: %s\n", plugDir)
		}
	}
	return nil
}

// cmdLaunchAgy launches an isolated `agy` CLI session routed through our local
// gateway without modifying global OAuth settings.
func cmdLaunchAgy(args []string) error {
	// agy-byom's own help must not be swallowed by the gateway liveness check
	// or forwarded to agy as if it were an agy flag.
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "--help" || a == "-h" || a == "help" {
			printAgyUsage()
			return nil
		}
	}

	store, err := config.NewStore("")
	if err != nil {
		return err
	}
	cfg := store.Get()
	base := antigravity.EndpointBase(cfg)

	// Quick liveness check
	client := &http.Client{Timeout: 2 * time.Second}
	if resp, err := client.Get(base + "/healthz"); err != nil {
		return fmt.Errorf("agy-byom gateway is not running at %s — start it with `agy-byom serve` or `agy-byom install`", base)
	} else {
		resp.Body.Close()
	}

	agyBin, err := exec.LookPath("agy")
	if err != nil {
		return fmt.Errorf("`agy` CLI not found in PATH: %w", err)
	}

	finalArgs := append([]string{}, args...)
	if !hasAgyModelFlag(args) {
		if defModel := agyDefaultModelArg(cfg); defModel != "" {
			finalArgs = append([]string{"--model", defModel}, finalArgs...)
		}
	}

	cmd := exec.Command(agyBin, finalArgs...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(),
		"GEMINI_API_KEY=agy-byom-local",
		"GOOGLE_GEMINI_BASE_URL="+base,
		"GEMINI_API_BASE_URL="+base,
		"AGY_BYOM_ACTIVE=1",
	)
	return cmd.Run()
}

func printAgyUsage() {
	fmt.Print(`Usage: agy-byom agy [--model <alias|provider/model>] [agy args...]

Launch the agy CLI with its Gemini endpoint pointed at the local agy-byom
gateway. Global Antigravity OAuth settings are left untouched.

  --model <ref>   Model to use; defaults to routing.defaultModel from the vault
  --help, -h      Show this help (agy-byom's, not agy's)
  --              Pass everything after it straight to agy

Any other arguments are forwarded to agy unchanged.
`)
}

func hasAgyModelFlag(args []string) bool {
	for _, a := range args {
		if a == "--" {
			return true // agy owns the rest, including any --model
		}
		if a == "--model" || a == "-model" || strings.HasPrefix(a, "--model=") || strings.HasPrefix(a, "-model=") {
			return true
		}
	}
	return false
}

// agyDefaultModelArg turns routing.defaultModel into something agy can resolve
// through the gateway. A "provider/model" ref is a vault address, so only the
// model part is sent — but a bare ID that merely contains slashes (OpenRouter's
// "anthropic/claude-sonnet-4.5", "meta-llama/Llama-3.3-70B") is a real model name
// and must be passed through whole.
func agyDefaultModelArg(cfg config.Config) string {
	ref := strings.TrimSpace(cfg.Routing.DefaultModel)
	if ref == "" {
		return ""
	}
	idx := strings.IndexByte(ref, '/')
	if idx <= 0 {
		return ref
	}
	prefix := ref[:idx]
	for _, p := range cfg.Providers {
		if strings.EqualFold(p.ID, prefix) {
			return ref[idx+1:]
		}
	}
	return ref
}

func cmdInstallPlugin(args []string) error {
	fset := flag.NewFlagSet("install-plugin", flag.ExitOnError)
	srcDir := fset.String("source", "", "Path to agy-byom plugin directory (default: ./plugin if present, else the copy embedded in this binary)")
	_ = fset.Parse(args)

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dstDir := installedPluginDir(home)
	if err := installPluginFrom(*srcDir, dstDir); err != nil {
		return err
	}
	fmt.Printf("✓ Installed Antigravity plugin (Sidecar UI, MCP, Rules, Skill) to:\n  %s\n", dstDir)
	return nil
}

// installPluginFrom writes the plugin into dstDir from src (explicit path,
// ./plugin in a repo checkout, or the copy embedded in this binary when neither
// exists) and points its MCP config at this binary. It is shared by
// `install-plugin` and the refresh `install` does, so both stay identical.
func installPluginFrom(src, dstDir string) error {
	if src == "" {
		// A repo checkout has plugin/plugin.json; a release binary run from
		// anywhere else falls back to the embedded copy, so CWD never matters.
		if _, err := os.Stat(filepath.Join("plugin", "plugin.json")); err == nil {
			src = "plugin"
		}
	} else if _, err := os.Stat(filepath.Join(src, "plugin.json")); err != nil {
		return fmt.Errorf("plugin.json not found in %s", src)
	}

	if src == "" {
		if err := os.RemoveAll(dstDir); err != nil {
			return err
		}
		if err := extractEmbeddedPlugin(dstDir); err != nil {
			return err
		}
	} else {
		absSrc, err := filepath.Abs(src)
		if err != nil {
			return err
		}
		absDst, err := filepath.Abs(dstDir)
		if err != nil {
			return err
		}
		if absSrc != absDst {
			if err := os.RemoveAll(dstDir); err != nil {
				return err
			}
			if err := copyDir(src, dstDir); err != nil {
				return err
			}
		}
	}
	// Migration: plugin <= 1.0.0 shipped a SessionStart hooks.json whose
	// injectSteps payload crashes the Antigravity IDE language server (2.5.x
	// proto scrubber panic). Remove any stale copy so old installs are safe.
	staleHooks := filepath.Join(dstDir, "hooks.json")
	if _, err := os.Stat(staleHooks); err == nil {
		if err := os.Remove(staleHooks); err == nil {
			fmt.Println("✓ Removed legacy SessionStart hook (crashes Antigravity IDE LS 2.5.x); status now lives in the Studio UI + MCP tools")
		}
	}
	patchInstalledPluginBinaryPaths(dstDir)
	return nil
}

// osExecutable is the executable-path seam so tests can exercise the binary
// preference without depending on where the test binary itself lives.
var osExecutable = os.Executable

// resolveInstalledBinaryPath picks the agy-byom binary the plugin's MCP config
// should launch. The running executable wins (that is the version the user just
// installed, wherever they put it), except when it is a throwaway build: `go
// run`, `go test` and Makefile builds live in a temp dir that vanishes, so
// pointing Antigravity at it would break the MCP server on the next reboot.
func resolveInstalledBinaryPath(home string) string {
	var candidates []string
	if exe, err := osExecutable(); err == nil && !isEphemeralBinary(exe) {
		candidates = append(candidates, exe)
	}
	if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
		candidates = append(candidates, filepath.Join(localApp, "agy-byom", "bin", "agy-byom.exe"))
	}
	candidates = append(candidates,
		filepath.Join(home, ".local", "bin", "agy-byom"),
		filepath.Join(home, ".local", "bin", "agy-byom.exe"),
	)
	if exe, err := osExecutable(); err == nil {
		candidates = append(candidates, exe)
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return ""
}

// isEphemeralBinary reports whether path is a build that will not outlive this
// command: `go run` and `go test` binaries live under a go-build cache dir, and
// a test binary is named *.test. A plain temp-dir build is a real binary the
// user may keep, so only the go-build shape and the .test suffix count.
func isEphemeralBinary(path string) bool {
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	if strings.HasSuffix(base, ".test") || strings.HasSuffix(base, ".test.exe") {
		return true
	}
	sep := string(os.PathSeparator)
	if strings.Contains(dir, sep+"go-build"+sep) || strings.HasSuffix(dir, sep+"go-build") {
		return true
	}
	return strings.HasPrefix(base, "go-build")
}

func patchInstalledPluginBinaryPaths(dstDir string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	binPath := resolveInstalledBinaryPath(home)
	if binPath == "" {
		return
	}

	mcpPath := filepath.Join(dstDir, "mcp_config.json")
	if raw, err := os.ReadFile(mcpPath); err == nil {
		var doc map[string]any
		if json.Unmarshal(raw, &doc) == nil {
			if servers, ok := doc["mcpServers"].(map[string]any); ok {
				if srv, ok := servers["agy-byom-telemetry"].(map[string]any); ok {
					srv["command"] = binPath
					if out, err := json.MarshalIndent(doc, "", "  "); err == nil {
						_ = os.WriteFile(mcpPath, append(out, '\n'), 0o644)
					}
				}
			}
		}
	}

	// hooks.json is intentionally no longer shipped (IDE LS 2.5.x panics on
	// SessionStart injectSteps payloads). Nothing to patch here.
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

// extractEmbeddedPlugin writes the plugin copy embedded in this binary
// (internal/plugin/dist) to dstDir, so release-binary users get the full
// BYOM Studio plugin without cloning the repository.
func extractEmbeddedPlugin(dstDir string) error {
	return fs.WalkDir(byomplugin.Assets, "dist", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel("dist", path)
		if err != nil {
			return err
		}
		target := filepath.Join(dstDir, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := byomplugin.Assets.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func cmdMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	cfgPath := fs.String("config", "", "Path to config.json vault")
	_ = fs.Parse(args)

	store, err := config.NewStore(*cfgPath)
	if err != nil {
		return err
	}
	return antigravity.RunMCPServer(antigravity.EndpointBase(store.Get()))
}

func cmdHook(args []string) error {
	if len(args) == 0 {
		fmt.Println("{}")
		return nil
	}
	switch args[0] {
	case "session-start":
		store, err := config.NewStore("")
		if err != nil {
			fmt.Println("{}")
			return nil
		}
		antigravity.RunSessionStartHook(antigravity.EndpointBase(store.Get()))
	case "pre-tool-use":
		antigravity.RunPreToolUseHook()
	default:
		fmt.Println("{}")
	}
	return nil
}

// pushUnlockToRunningGateway applies the unlock flag to a running gateway so it
// takes effect without a service restart (CLI and gateway are separate processes
// sharing the vault). It round-trips the gateway's own config (masked secrets are
// preserved by UpdateFromAPI) with only the flag flipped. Errors are returned so
// callers can distinguish a live update from a setting saved only to the local vault.
func pushUnlockToRunningGateway(cfg config.Config, unlock bool) error {
	base := antigravity.EndpointBase(cfg)
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(base + "/api/v1/config")
	if err != nil {
		return fmt.Errorf("read running gateway config: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return gatewayConfigHTTPError("GET", resp)
	}

	var wrap struct {
		Config *config.Config `json:"config"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&wrap); err != nil {
		return fmt.Errorf("decode running gateway config: %w", err)
	}
	if wrap.Config == nil || wrap.Config.SchemaVersion == 0 || wrap.Config.Server.Host == "" || wrap.Config.Server.Port == 0 {
		return fmt.Errorf("GET /api/v1/config returned an incomplete config object")
	}
	wrap.Config.Antigravity.UnlockOrchestrator = unlock
	body, err := json.Marshal(wrap.Config)
	if err != nil {
		return fmt.Errorf("encode updated gateway config: %w", err)
	}
	req, err := http.NewRequest(http.MethodPost, base+"/api/v1/config", strings.NewReader(string(body)))
	if err != nil {
		return fmt.Errorf("create gateway config update: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	r2, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("update running gateway config: %w", err)
	}
	defer r2.Body.Close()
	if r2.StatusCode < http.StatusOK || r2.StatusCode >= http.StatusMultipleChoices {
		return gatewayConfigHTTPError("POST", r2)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(r2.Body, 1<<20))
	return nil
}

func gatewayConfigHTTPError(method string, resp *http.Response) error {
	var payload struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&payload)
	detail := strings.Join(strings.Fields(payload.Error), " ")
	if runes := []rune(detail); len(runes) > 256 {
		detail = string(runes[:256])
	}
	if detail == "" {
		return fmt.Errorf("%s /api/v1/config returned HTTP %d", method, resp.StatusCode)
	}
	return fmt.Errorf("%s /api/v1/config returned HTTP %d: %s", method, resp.StatusCode, detail)
}
