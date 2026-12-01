package antigravity

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"agy-byom/internal/config"
)

// CustomModelEntry matches Antigravity CLI's exact customModelsConfig.customModels
// array entry schema (modelName + label).
type CustomModelEntry struct {
	ModelName string `json:"modelName"`
	Label     string `json:"label"`
}

type SyncStatus struct {
	SettingsPath   string             `json:"settingsPath"`
	SettingsExists bool               `json:"settingsExists"`
	BackupExists   bool               `json:"backupExists"`
	SyncedKeys     []string           `json:"syncedKeys"`
	PendingKeys    []string           `json:"pendingKeys"`
	InSync         bool               `json:"inSync"`
	DesktopHook    DesktopHookStatus  `json:"desktopHook"`
	IDE            IDESyncStatus      `json:"ide"`
	Snippet        []CustomModelEntry `json:"snippet"`
	EndpointBase   string             `json:"endpointBase"`
}

func DefaultSettingsPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
}

func ResolveSettingsPath(cfg config.Config) string {
	if strings.TrimSpace(cfg.Antigravity.SettingsPath) != "" {
		return cfg.Antigravity.SettingsPath
	}
	return DefaultSettingsPath()
}

func EndpointBase(cfg config.Config) string {
	host := cfg.Server.Host
	if host == "" {
		host = config.DefaultListenHost
	}
	port := cfg.Server.Port
	if port == 0 {
		port = config.DefaultListenPort
	}
	return fmt.Sprintf("http://%s:%d", host, port)
}

// BuildCustomModelsList generates the exact customModelsConfig.customModels array
// exposing only the user's real enabled models (no redundant fast/pro aliases).
func BuildCustomModelsList(cfg config.Config) []CustomModelEntry {
	base := EndpointBase(cfg)
	prefix := strings.TrimSpace(cfg.Antigravity.ModelPrefix)
	out := make([]CustomModelEntry, 0)

	for _, p := range cfg.Providers {
		if !p.Enabled {
			continue
		}
		for _, m := range p.Models {
			if !m.Enabled {
				continue
			}
			label := m.Name
			if label == "" {
				label = m.ID
			}
			if prefix != "" {
				label = prefix + label
			}
			out = append(out, CustomModelEntry{
				ModelName: fmt.Sprintf("gemini-api://%s/models/%s", base, m.ID),
				Label:     label,
			})
		}
	}
	return out
}

func GetSyncStatus(cfg config.Config) SyncStatus {
	path := ResolveSettingsPath(cfg)
	desired := BuildCustomModelsList(cfg)
	base := EndpointBase(cfg)
	desktop := GetDesktopHookStatus()

	st := SyncStatus{
		SettingsPath: path,
		DesktopHook:  desktop,
		IDE:          GetIDESyncStatus(cfg),
		Snippet:      desired,
		EndpointBase: base,
	}

	if _, err := os.Stat(path + ".agy-byom.bak"); err == nil {
		st.BackupExists = true
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		for _, entry := range desired {
			st.PendingKeys = append(st.PendingKeys, entry.Label)
		}
		sort.Strings(st.PendingKeys)
		return st
	}
	st.SettingsExists = true

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return st
	}

	existing := extractCustomModelNames(doc)
	for _, want := range desired {
		if existing[want.ModelName] {
			st.SyncedKeys = append(st.SyncedKeys, want.Label)
		} else {
			st.PendingKeys = append(st.PendingKeys, want.Label)
		}
	}
	sort.Strings(st.SyncedKeys)
	sort.Strings(st.PendingKeys)
	st.InSync = len(desired) > 0 && len(st.PendingKeys) == 0 && (runtime.GOOS == "windows" || desktop.Installed)
	return st
}

// ApplySync enables ALL THREE surfaces:
//  1. Antigravity Desktop App 2.0 native model dropdown integration (via fail-safe env.sh hook)
//  2. Antigravity CLI settings.json customModelsConfig.customModels array (with backup, OAuth untouched)
//  3. Antigravity IDE user settings.json (jetski.cloudCodeUrl + language server env), when the IDE is installed
func ApplySync(cfg config.Config) (SyncStatus, error) {
	// Serialize in-process callers (HTTP + CLI in the same gateway process)...
	syncMu.Lock()
	defer syncMu.Unlock()
	// ...and other agy-byom processes across the whole multi-surface
	// read-modify-write cycle. Antigravity itself does not take this lock, but
	// each surface re-reads the file under the lock right before writing, so
	// the read→rename window stays as small as possible.
	unlock, err := lockSyncSettings()
	if err != nil {
		return SyncStatus{}, err
	}
	defer unlock()

	if _, err := InstallDesktopHook(cfg); err != nil {
		return SyncStatus{}, fmt.Errorf("install desktop env hook: %w", err)
	}
	if err := applyCLISettings(cfg); err != nil {
		return SyncStatus{}, err
	}
	if _, err := applyIDESettings(cfg); err != nil {
		return SyncStatus{}, fmt.Errorf("apply IDE settings: %w", err)
	}
	return GetSyncStatus(cfg), nil
}

func applyCLISettings(cfg config.Config) error {
	path := ResolveSettingsPath(cfg)
	if path == "" {
		return errors.New("could not determine Antigravity settings.json path")
	}

	basePrefix := "gemini-api://" + EndpointBase(cfg) + "/models/"
	desired := BuildCustomModelsList(cfg)

	// Antigravity (or the user) may rewrite settings.json between our read and
	// rename without taking our advisory lock. Each attempt re-reads the
	// freshest document, preserves non-agy-byom entries, re-applies our owned
	// keys, writes atomically, and verifies the result. Bounded retries keep
	// the read→rename window vanishingly small without livelocking.
	const maxAttempts = 5
	for attempt := 0; ; attempt++ {
		doc := map[string]any{}
		if raw, rerr := os.ReadFile(path); rerr == nil {
			if uerr := json.Unmarshal(raw, &doc); uerr != nil {
				return fmt.Errorf("parse existing %s: %w", path, uerr)
			}
			if attempt == 0 {
				bakPath := path + ".agy-byom.bak"
				if _, berr := os.Stat(bakPath); errors.Is(berr, os.ErrNotExist) {
					if werr := os.WriteFile(bakPath, raw, 0o600); werr != nil {
						return fmt.Errorf("write backup %s: %w", bakPath, werr)
					}
				}
			}
		} else if !errors.Is(rerr, os.ErrNotExist) {
			return rerr
		}

		cmc, _ := doc["customModelsConfig"].(map[string]any)
		if cmc == nil {
			cmc = map[string]any{}
		}
		// Keep non-agy-byom entries from the freshest file.
		kept := make([]any, 0)
		if arr, ok := cmc["customModels"].([]any); ok {
			for _, item := range arr {
				if m, ok := item.(map[string]any); ok {
					if mn, _ := m["modelName"].(string); strings.HasPrefix(mn, basePrefix) {
						continue
					}
				}
				kept = append(kept, item)
			}
		}
		for _, entry := range desired {
			kept = append(kept, map[string]any{
				"modelName": entry.ModelName,
				"label":     entry.Label,
			})
		}
		cmc["customModels"] = kept
		doc["customModelsConfig"] = cmc

		if err := writeJSONAtomic(path, doc); err != nil {
			return err
		}
		if len(desired) == 0 {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			if errors.Is(rerr, os.ErrNotExist) && attempt < maxAttempts-1 {
				continue
			}
			return rerr
		}
		var check map[string]any
		if json.Unmarshal(raw, &check) != nil {
			if attempt < maxAttempts-1 {
				continue
			}
			return fmt.Errorf("parse written %s: file corrupted by concurrent writer", path)
		}
		names := extractCustomModelNames(check)
		verified := true
		for _, entry := range desired {
			if !names[entry.ModelName] {
				verified = false
				break
			}
		}
		if verified {
			return nil
		}
		if attempt >= maxAttempts-1 {
			return fmt.Errorf("settings.json kept being rewritten by another process; gateway models not applied")
		}
	}
}

// RemoveSync cleanly removes the Desktop App env hook, agy-byom entries from
// Antigravity CLI settings.json, and the gateway keys from IDE settings.json.
func RemoveSync(cfg config.Config) (SyncStatus, error) {
	syncMu.Lock()
	defer syncMu.Unlock()
	unlock, err := lockSyncSettings()
	if err != nil {
		return SyncStatus{}, err
	}
	defer unlock()

	_, _ = RemoveDesktopHook()
	_ = removeIDESettings(cfg)

	path := ResolveSettingsPath(cfg)
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return GetSyncStatus(cfg), nil
		}
		return SyncStatus{}, err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return SyncStatus{}, err
	}
	cmc, ok := doc["customModelsConfig"].(map[string]any)
	if !ok || cmc == nil {
		return GetSyncStatus(cfg), nil
	}

	basePrefix := "gemini-api://" + EndpointBase(cfg) + "/models/"
	kept := make([]any, 0)
	if arr, ok := cmc["customModels"].([]any); ok {
		for _, item := range arr {
			if m, ok := item.(map[string]any); ok {
				if mn, _ := m["modelName"].(string); strings.HasPrefix(mn, basePrefix) {
					continue
				}
			}
			kept = append(kept, item)
		}
	}
	if len(kept) == 0 {
		delete(cmc, "customModels")
	} else {
		cmc["customModels"] = kept
	}
	if len(cmc) == 0 {
		delete(doc, "customModelsConfig")
	} else {
		doc["customModelsConfig"] = cmc
	}

	if err := writeJSONAtomic(path, doc); err != nil {
		return SyncStatus{}, err
	}
	return GetSyncStatus(cfg), nil
}

func extractCustomModelNames(doc map[string]any) map[string]bool {
	out := map[string]bool{}
	cmc, ok := doc["customModelsConfig"].(map[string]any)
	if !ok {
		return out
	}
	if arr, ok := cmc["customModels"].([]any); ok {
		for _, item := range arr {
			if m, ok := item.(map[string]any); ok {
				if mn, _ := m["modelName"].(string); mn != "" {
					out[mn] = true
				}
			}
		}
	}
	return out
}

func writeJSONAtomic(path string, doc any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')

	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if runtime.GOOS != "windows" {
		_ = tmp.Chmod(0o600)
	}
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, path)
}
