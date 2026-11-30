package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// DefaultOMPModelsPath returns ~/.omp/agent/models.yml.
func DefaultOMPModelsPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".omp", "agent", "models.yml")
}

// ImportOMPFile parses OMP's models.yml (pure Go, zero external deps) and
// returns normalized ProviderConfig slices ready to merge into agy-byom.
func ImportOMPFile(path string) ([]ProviderConfig, error) {
	if path == "" {
		path = DefaultOMPModelsPath()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read OMP models file %s: %w", path, err)
	}
	return ParseOMPModelsYAML(string(raw))
}

// ParseOMPModelsYAML parses OMP's structured providers/models YAML document.
func ParseOMPModelsYAML(content string) ([]ProviderConfig, error) {
	var providers []ProviderConfig
	var curProv *ProviderConfig
	var curModel *ModelConfig

	inProviders := false
	inModels := false
	inThinking := false
	listTarget := "" // "efforts" or "input"
	provIndent := -1
	modelIndent := -1
	curModelBaseURL := ""
	var splitModels []ModelConfig
	var splitURLs []string

	flushModel := func() {
		if curModel != nil && curProv != nil {
			normalizeImportedModel(curProv, curModel)
			if curModelBaseURL != "" && curModelBaseURL != curProv.BaseURL {
				splitModels = append(splitModels, *curModel)
				splitURLs = append(splitURLs, curModelBaseURL)
			} else {
				curProv.Models = append(curProv.Models, *curModel)
			}
			curModel = nil
			curModelBaseURL = ""
		}
	}
	flushProvider := func() {
		flushModel()
		if curProv != nil {
			if curProv.Name == "" {
				curProv.Name = titleCase(curProv.ID)
			}
			switch strings.ToLower(strings.TrimSpace(curProv.API)) {
			case "", "anthropic", "anthropic-messages":
				curProv.API = "anthropic-messages"
			case "openai", "openai-compatible", "openai-completions", "chat-completions":
				curProv.API = "openai-compatible"
			}
			if curProv.AuthType == "" {
				if curProv.API == "openai-compatible" {
					curProv.AuthType = "bearer"
				} else {
					curProv.AuthType = "apiKey"
				}
			}
			providers = append(providers, *curProv)
			// OMP allows a per-model baseUrl override; the gateway routes one
			// base URL per provider, so emit those models as split providers.
			for i, m := range splitModels {
				sp := *curProv
				sp.ID = uniqueProviderID(providers, curProv.ID+"-"+sanitizeProviderSuffix(m.ID))
				sp.Name = curProv.Name + " (" + m.Name + ")"
				sp.BaseURL = splitURLs[i]
				sp.Models = []ModelConfig{m}
				providers = append(providers, sp)
			}
			splitModels = nil
			splitURLs = nil
			curProv = nil
		}
	}

	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := countIndent(line)

		if indent == 0 {
			if trimmed == "providers:" {
				inProviders = true
				continue
			}
			// Any other top-level key ends providers block
			if inProviders {
				flushProvider()
				inProviders = false
			}
			continue
		}
		if !inProviders {
			continue
		}

		// Detect provider header (first indent level under providers:)
		if provIndent == -1 {
			provIndent = indent
		}
		if indent == provIndent && strings.HasSuffix(trimmed, ":") && !strings.HasPrefix(trimmed, "-") {
			flushProvider()
			pid := strings.TrimSuffix(trimmed, ":")
			pid = unquoteYAML(pid)
			curProv = &ProviderConfig{
				ID:      pid,
				Name:    titleCase(pid),
				Enabled: true,
				Source:  "omp",
			}
			inModels = false
			inThinking = false
			listTarget = ""
			modelIndent = -1
			continue
		}

		if curProv == nil {
			continue
		}

		// Handle list items under efforts or input
		if strings.HasPrefix(trimmed, "- ") && listTarget != "" && curModel != nil && indent > modelIndent {
			val := unquoteYAML(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")))
			if listTarget == "efforts" {
				curModel.Thinking.Efforts = append(curModel.Thinking.Efforts, val)
				continue
			}
			if listTarget == "input" {
				curModel.Inputs = append(curModel.Inputs, val)
				continue
			}
		}

		// New model list item under models:
		if inModels && strings.HasPrefix(trimmed, "- ") {
			if modelIndent == -1 || indent <= modelIndent {
				flushModel()
				modelIndent = indent
				curModel = &ModelConfig{
					Enabled:       true,
					SupportsTools: true,
					Tags:          []string{"omp", "unlimited"},
				}
				inThinking = false
				listTarget = ""
				curModelBaseURL = ""
				rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
				if k, v, ok := splitYAMLKV(rest); ok {
					applyModelField(curModel, k, v)
				}
				continue
			}
		}

		// Check if we exited models or thinking based on indentation
		if inModels && modelIndent != -1 && indent < modelIndent {
			flushModel()
			inModels = false
			inThinking = false
			listTarget = ""
		}

		k, v, ok := splitYAMLKV(trimmed)
		if !ok {
			continue
		}

		if !inModels {
			switch k {
			case "baseUrl":
				curProv.BaseURL = v
			case "api":
				curProv.API = v
			case "auth":
				curProv.AuthType = v
			case "apiKey":
				curProv.APIKey = NewSecret(v)
			case "name":
				curProv.Name = v
			case "models":
				inModels = true
				modelIndent = -1
			}
			continue
		}

		// Inside a model entry
		if curModel == nil {
			continue
		}

		if inThinking && indent <= modelIndent+2 && k != "mode" && k != "efforts" && k != "defaultLevel" && k != "budgetTokens" {
			inThinking = false
			listTarget = ""
		}

		if k == "thinking" && v == "" {
			inThinking = true
			listTarget = ""
			continue
		}
		if k == "input" && v == "" {
			listTarget = "input"
			curModel.Inputs = nil
			continue
		}
		if inThinking {
			switch k {
			case "mode":
				curModel.Thinking.Mode = v
				listTarget = ""
			case "efforts":
				listTarget = "efforts"
				curModel.Thinking.Efforts = nil
			case "defaultLevel":
				curModel.Thinking.DefaultLevel = v
				listTarget = ""
			case "budgetTokens":
				if n, err := strconv.Atoi(v); err == nil {
					curModel.Thinking.BudgetTokens = n
				}
				listTarget = ""
			}
			continue
		}

		if k == "baseUrl" {
			curModelBaseURL = v
			continue
		}

		listTarget = ""
		applyModelField(curModel, k, v)
	}

	flushProvider()
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(providers) == 0 {
		return nil, fmt.Errorf("no providers found in OMP models.yml")
	}
	return providers, nil
}

// MergeOMPIntoConfig upserts OMP providers into cfg and auto-populates smart
// routing defaults (fast/background vs pro/multimodal) when not yet configured.
func MergeOMPIntoConfig(cfg *Config, imported []ProviderConfig) (addedProviders, updatedProviders, totalModels int) {
	byID := make(map[string]int, len(cfg.Providers))
	for i, p := range cfg.Providers {
		byID[p.ID] = i
	}

	for _, imp := range imported {
		totalModels += len(imp.Models)
		if idx, exists := byID[imp.ID]; exists {
			existing := cfg.Providers[idx]
			if imp.APIKey.IsEmpty() {
				imp.APIKey = existing.APIKey
			}
			cfg.Providers[idx] = imp
			updatedProviders++
		} else {
			cfg.Providers = append(cfg.Providers, imp)
			byID[imp.ID] = len(cfg.Providers) - 1
			addedProviders++
		}
	}

	pruneStaleRoutes(cfg)
	AutoConfigureSmartRouting(cfg)
	return addedProviders, updatedProviders, totalModels
}

// AutoConfigureSmartRouting picks sensible tier, background, multimodal, and
// fallback routes based on the available enabled models.
func AutoConfigureSmartRouting(cfg *Config) {
	var fastRef, proRef, multiRef string
	var allRefs []string

	for _, p := range cfg.Providers {
		if !p.Enabled {
			continue
		}
		for _, m := range p.Models {
			if !m.Enabled {
				continue
			}
			ref := p.ID + "/" + m.ID
			allRefs = append(allRefs, ref)
			lower := strings.ToLower(m.ID + " " + m.Name)

			if m.SupportsMedia("image") || m.SupportsMedia("video") {
				if multiRef == "" {
					multiRef = ref
				}
			}
			isFast := strings.Contains(lower, "flash") || strings.Contains(lower, "lite") || strings.Contains(lower, "fast") || strings.Contains(lower, "haiku")
			isPro := !isFast && (strings.Contains(lower, "-max") || strings.Contains(lower, " max") || strings.Contains(lower, "pro") || strings.Contains(lower, "opus") || strings.Contains(lower, "sonnet"))
			if isFast {
				if fastRef == "" {
					fastRef = ref
				}
			}
			if isPro {
				if proRef == "" {
					proRef = ref
				}
			}
		}
	}

	if len(allRefs) == 0 {
		return
	}
	if fastRef == "" {
		fastRef = allRefs[0]
	}
	if proRef == "" {
		if len(allRefs) > 1 {
			proRef = allRefs[1]
		} else {
			proRef = allRefs[0]
		}
	}
	if multiRef == "" {
		multiRef = proRef
	}

	if cfg.Routing.TierMap == nil {
		cfg.Routing.TierMap = map[string]string{}
	}
	if cfg.Routing.DefaultModel == "" {
		cfg.Routing.DefaultModel = fastRef
	}
	if cfg.Routing.TierMap["flash"] == "" {
		cfg.Routing.TierMap["flash"] = fastRef
	}
	if cfg.Routing.TierMap["flash_lite"] == "" {
		cfg.Routing.TierMap["flash_lite"] = fastRef
	}
	if cfg.Routing.TierMap["pro"] == "" {
		cfg.Routing.TierMap["pro"] = proRef
	}
	if cfg.Routing.BackgroundModel == "" {
		cfg.Routing.BackgroundModel = fastRef
	}
	if cfg.Routing.BackgroundEffort == "" {
		cfg.Routing.BackgroundEffort = "minimal"
	}
	if cfg.Routing.MultimodalModel == "" {
		cfg.Routing.MultimodalModel = multiRef
	}
	if len(cfg.Routing.FallbackOrder) == 0 {
		cfg.Routing.FallbackOrder = allRefs
	}
}

func normalizeImportedModel(p *ProviderConfig, m *ModelConfig) {
	if m.Alias == "" {
		m.Alias = strings.ToLower(m.ID)
	}
	if m.Name == "" {
		m.Name = m.ID
	}
	if len(m.Inputs) == 0 {
		m.Inputs = []string{"text"}
	}
	if m.ContextWindow <= 0 {
		m.ContextWindow = 200000
	}
	if m.MaxTokens <= 0 {
		m.MaxTokens = 32768
	}
	if m.DefaultMaxOut <= 0 {
		m.DefaultMaxOut = min(32768, m.MaxTokens)
	}
	lower := strings.ToLower(m.ID)
	if strings.Contains(lower, "flash") || strings.Contains(lower, "lite") {
		m.Tags = appendUnique(m.Tags, "fast")
	} else if strings.Contains(lower, "-max") || strings.Contains(lower, "pro") || strings.Contains(lower, "opus") {
		m.Tags = appendUnique(m.Tags, "deep")
	}
	if m.SupportsMedia("image") || m.SupportsMedia("video") {
		m.Tags = appendUnique(m.Tags, "multimodal")
	}
	_ = p
}

func applyModelField(m *ModelConfig, k, v string) {
	switch k {
	case "id":
		m.ID = v
	case "name":
		m.Name = v
	case "alias":
		m.Alias = v
	case "reasoning":
		m.Reasoning = v == "true"
	case "supportsTools":
		m.SupportsTools = v == "true"
	case "contextWindow":
		if n, err := strconv.Atoi(v); err == nil {
			m.ContextWindow = n
		}
	case "maxTokens":
		if n, err := strconv.Atoi(v); err == nil {
			m.MaxTokens = n
		}
	}
}

func splitYAMLKV(s string) (string, string, bool) {
	idx := strings.IndexByte(s, ':')
	if idx <= 0 {
		return "", "", false
	}
	k := strings.TrimSpace(s[:idx])
	v := strings.TrimSpace(s[idx+1:])
	// Strip inline comments outside quotes
	if !strings.HasPrefix(v, "\"") && !strings.HasPrefix(v, "'") {
		if hash := strings.Index(v, " #"); hash >= 0 {
			v = strings.TrimSpace(v[:hash])
		}
	}
	return unquoteYAML(k), unquoteYAML(v), true
}

func unquoteYAML(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func countIndent(line string) int {
	n := 0
	for _, r := range line {
		if r == ' ' {
			n++
		} else if r == '\t' {
			n += 2
		} else {
			break
		}
	}
	return n
}

func titleCase(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func appendUnique(slice []string, item string) []string {
	for _, s := range slice {
		if s == item {
			return slice
		}
	}
	return append(slice, item)
}

// sanitizeProviderSuffix lowercases and reduces a model ID to [a-z0-9-] so it
// can be appended to a provider ID (IDs must not contain spaces or slashes).
func sanitizeProviderSuffix(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func uniqueProviderID(existing []ProviderConfig, base string) string {
	used := make(map[string]bool, len(existing))
	for _, p := range existing {
		used[p.ID] = true
	}
	if !used[base] {
		return base
	}
	for i := 2; ; i++ {
		cand := base + "-" + strconv.Itoa(i)
		if !used[cand] {
			return cand
		}
	}
}

// pruneStaleRoutes drops routing references to provider/model pairs that no
// longer exist, e.g. after an import moved a model into a split provider.
// Alias-only references (no "/") are left untouched.
func pruneStaleRoutes(cfg *Config) {
	live := make(map[string]bool)
	for _, p := range cfg.Providers {
		for _, m := range p.Models {
			live[p.ID+"/"+m.ID] = true
		}
	}
	stale := func(ref string) bool { return strings.Contains(ref, "/") && !live[ref] }
	for tier, ref := range cfg.Routing.TierMap {
		if stale(ref) {
			delete(cfg.Routing.TierMap, tier)
		}
	}
	if stale(cfg.Routing.DefaultModel) {
		cfg.Routing.DefaultModel = ""
	}
	if stale(cfg.Routing.BackgroundModel) {
		cfg.Routing.BackgroundModel = ""
	}
	if stale(cfg.Routing.MultimodalModel) {
		cfg.Routing.MultimodalModel = ""
	}
	kept := cfg.Routing.FallbackOrder[:0]
	for _, ref := range cfg.Routing.FallbackOrder {
		if !stale(ref) {
			kept = append(kept, ref)
		}
	}
	cfg.Routing.FallbackOrder = kept
}
