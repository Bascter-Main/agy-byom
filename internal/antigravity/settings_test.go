package antigravity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agy-byom/internal/config"
)

func TestApplyAndRemoveSyncPreservesUserSettings(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, "settings.json")

	initial := `{
  "allowNonWorkspaceAccess": true,
  "model": "Gemini 4 Neon (High)",
  "trustedWorkspaces": ["/home/lucas/Documents/agy-byom"]
}`
	if err := os.WriteFile(settingsPath, []byte(initial), 0o600); err != nil {
		t.Fatalf("write initial settings: %v", err)
	}

	cfg := config.DefaultConfig()
	cfg.Antigravity.SettingsPath = settingsPath
	// Point IDE sync at a temp path too: RemoveSync/ApplySync must NEVER touch
	// the real ~/.config/Antigravity IDE/User/settings.json during tests.
	cfg.Antigravity.IDESettingsPath = filepath.Join(dir, "ide-settings.json")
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
				ContextWindow: 1000000,
				MaxTokens:     512000,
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
				Inputs:        []string{"text", "image", "video"},
				ContextWindow: 1000000,
				MaxTokens:     393216,
			}},
		},
	}
	config.AutoConfigureSmartRouting(&cfg)

	if err := applyCLISettings(cfg); err != nil {
		t.Fatalf("applyCLISettings: %v", err)
	}
	st := GetSyncStatus(cfg)
	if !st.BackupExists || len(st.SyncedKeys) != 2 || len(st.PendingKeys) != 0 {
		t.Fatalf("expected 2 synced models (MiniMax & Qwen) and backup, got %+v", st)
	}

	// Ensure original user settings were untouched AND customModels is a JSON array
	raw, _ := os.ReadFile(settingsPath)
	var doc map[string]any
	_ = json.Unmarshal(raw, &doc)
	if doc["model"] != "Gemini 4 Neon (High)" {
		t.Fatalf("user model setting was clobbered: %+v", doc)
	}
	cmc := doc["customModelsConfig"].(map[string]any)
	arr, ok := cmc["customModels"].([]any)
	if !ok || len(arr) != 2 {
		t.Fatalf("expected customModels to be JSON array of length 2, got %#v", cmc["customModels"])
	}

	// Remove sync and verify cleanup
	st2, err := RemoveSync(cfg)
	if err != nil {
		t.Fatalf("RemoveSync: %v", err)
	}
	if len(st2.SyncedKeys) != 0 {
		t.Fatalf("expected 0 synced keys after remove, got %+v", st2)
	}
	raw2, _ := os.ReadFile(settingsPath)
	var doc2 map[string]any
	_ = json.Unmarshal(raw2, &doc2)
	if doc2["allowNonWorkspaceAccess"] != true {
		t.Fatalf("user setting lost after remove")
	}
}

func TestInteractiveHangRiskDetector(t *testing.T) {
	if r := detectInteractiveHangRisk("vim main.go"); r == "" {
		t.Fatalf("expected vim to be flagged")
	}
	if r := detectInteractiveHangRisk("git commit"); r == "" {
		t.Fatalf("expected bare git commit to be flagged")
	}
	if r := detectInteractiveHangRisk(`git commit -m "fix bug"`); r != "" {
		t.Fatalf("expected git commit -m to be allowed, got: %s", r)
	}
	if r := detectInteractiveHangRisk("go test ./..."); r != "" {
		t.Fatalf("expected go test to be allowed, got: %s", r)
	}
}

func TestCrossPlatformServiceTemplates(t *testing.T) {
	plist := buildLaunchAgentPlist(`/Users/dev/My & Apps/agy-byom`, `/Users/dev/Library/Logs/agy-byom.log`)
	if !strings.Contains(plist, `My &amp; Apps`) || !strings.Contains(plist, `<key>StandardOutPath</key>`) {
		t.Fatalf("unexpected LaunchAgent plist: %s", plist)
	}
	if err := xmlEscape(`/Users/dev/My & Apps/agy-byom`); err != `/Users/dev/My &amp; Apps/agy-byom` {
		t.Fatalf("unexpected xmlEscape: %s", err)
	}
	if q := quoteSystemdArg(`/opt/My "Apps"/agy-byom`); q != `"/opt/My \"Apps\"/agy-byom"` {
		t.Fatalf("unexpected quoteSystemdArg: %s", q)
	}
	vbs := buildWindowsStartupVBS(`C:\Program Files\agy-byom\agy-byom.exe`)
	if !strings.Contains(vbs, "\r\n") || !strings.Contains(vbs, `C:\Program Files\agy-byom\agy-byom.exe`) {
		t.Fatalf("unexpected Windows VBS: %q", vbs)
	}
}
