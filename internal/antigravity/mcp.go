package antigravity

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// RunMCPServer implements a minimal, zero-dependency stdio MCP server exposing
// agy-byom telemetry and routing tools to Antigravity agents.
func RunMCPServer(gatewayBaseURL string) error {
	gatewayBaseURL = strings.TrimRight(gatewayBaseURL, "/")
	client := &http.Client{Timeout: 4 * time.Second}

	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	enc := json.NewEncoder(os.Stdout)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			continue
		}
		// JSON-RPC notifications have no ID and must not receive a response
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}

		resp := rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
		}

		switch req.Method {
		case "initialize":
			resp.Result = map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    "agy-byom-telemetry",
					"version": "1.0.0",
				},
			}

		case "tools/list":
			resp.Result = map[string]any{
				"tools": []map[string]any{
					{
						"name":        "byom_status",
						"description": "Get live status, active providers, model routing, and circuit breaker health of agy-byom.",
						"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
					},
					{
						"name":        "byom_stats",
						"description": "Get token usage, cache hit rate, average latency, and per-model breakdown from agy-byom.",
						"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
					},
					{
						"name":        "byom_routes",
						"description": "Inspect tier mapping (flash/pro), background guard, multimodal auto-routing, and fallback order.",
						"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
					},
				},
			}

		case "tools/call":
			var params struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(req.Params, &params)
			text, isErr := handleMCPTool(client, gatewayBaseURL, params.Name)
			resp.Result = map[string]any{
				"content": []map[string]any{{
					"type": "text",
					"text": text,
				}},
				"isError": isErr,
			}

		case "ping":
			resp.Result = map[string]any{}

		default:
			resp.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
		}

		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func handleMCPTool(client *http.Client, baseURL, name string) (string, bool) {
	endpoint := baseURL + "/api/v1/overview"
	if name == "byom_routes" {
		endpoint = baseURL + "/api/v1/config"
	}
	res, err := client.Get(endpoint)
	if err != nil {
		return fmt.Sprintf("agy-byom gateway not reachable at %s: %v. Start it with `agy-byom serve`.", baseURL, err), true
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "failed to read gateway response: " + err.Error(), true
	}
	if res.StatusCode >= 400 {
		return fmt.Sprintf("gateway returned HTTP %d: %s", res.StatusCode, string(body)), true
	}

	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		return string(body), false
	}

	switch name {
	case "byom_status":
		compact := map[string]any{
			"gateway":  baseURL,
			"health":   parsed["health"],
			"inFlight": parsed["inFlight"],
			"uptime":   parsed["uptimeSec"],
			"models":   parsed["models"],
		}
		b, _ := json.MarshalIndent(compact, "", "  ")
		return string(b), false
	case "byom_stats":
		b, _ := json.MarshalIndent(parsed["summary"], "", "  ")
		return string(b), false
	case "byom_routes":
		compact := map[string]any{
			"routing":    parsed["routing"],
			"guardrails": parsed["guardrails"],
		}
		b, _ := json.MarshalIndent(compact, "", "  ")
		return string(b), false
	default:
		return "unknown tool: " + name, true
	}
}

// RunSessionStartHook emits a valid Antigravity SessionStart JSON hook payload
// with a concise user_markdown status banner when agy-byom is running.
// Returns `{}` cleanly (<250ms) when offline so it never blocks a session.
func RunSessionStartHook(gatewayBaseURL string) {
	// Drain stdin with a short bound so an unclosed pipe never hangs session start
	drained := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(os.Stdin, 256*1024))
		close(drained)
	}()
	select {
	case <-drained:
	case <-time.After(100 * time.Millisecond):
	}

	client := &http.Client{Timeout: 250 * time.Millisecond}
	res, err := client.Get(strings.TrimRight(gatewayBaseURL, "/") + "/api/v1/overview")
	if err != nil {
		fmt.Println("{}")
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		fmt.Println("{}")
		return
	}
	var payload struct {
		Summary struct {
			TotalRequests      int64   `json:"totalRequests"`
			OverallCacheHitPct float64 `json:"overallCacheHitPct"`
		} `json:"summary"`
		Models []struct {
			Ref string `json:"ref"`
		} `json:"models"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		fmt.Println("{}")
		return
	}
	refs := make([]string, 0, len(payload.Models))
	for _, m := range payload.Models {
		refs = append(refs, m.Ref)
	}
	banner := fmt.Sprintf("⚡ **agy-byom active** (`%s`) · Models: `%s` · Requests: `%d` · Cache hit: `%.1f%%`",
		gatewayBaseURL, strings.Join(refs, "`, `"), payload.Summary.TotalRequests, payload.Summary.OverallCacheHitPct)
	out := map[string]any{
		"injectSteps": []map[string]any{{
			"systemMessage": map[string]any{
				"systemMessage": "",
				"metadata": map[string]any{
					"user_markdown": banner,
				},
			},
		}},
	}
	_ = json.NewEncoder(os.Stdout).Encode(out)
}

// RunPreToolUseHook implements Antigravity's PreToolUse JSON contract to guard
// against interactive terminal commands that hang autonomous agents (e.g., vim,
// less, git commit without -m) and to provide safe concurrency hints.
func RunPreToolUseHook() {
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 512*1024))
	if err != nil || len(raw) == 0 {
		fmt.Println(`{"decision":"allow"}`)
		return
	}
	var payload struct {
		ToolCall struct {
			Name string         `json:"name"`
			Args map[string]any `json:"args"`
		} `json:"toolCall"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		fmt.Println(`{"decision":"allow"}`)
		return
	}

	if payload.ToolCall.Name == "run_command" {
		cmdLine, _ := payload.ToolCall.Args["CommandLine"].(string)
		if reason := detectInteractiveHangRisk(cmdLine); reason != "" {
			_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
				"decision": "ask",
				"reason":   "[agy-byom PreToolUse guard] " + reason,
			})
			return
		}
	}

	fmt.Println(`{"decision":"allow"}`)
}

func detectInteractiveHangRisk(cmd string) string {
	trimmed := strings.TrimSpace(cmd)
	if trimmed == "" {
		return ""
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return ""
	}
	first := fields[0]
	interactiveBins := map[string]bool{
		"vim": true, "vi": true, "nvim": true, "nano": true,
		"less": true, "more": true, "man": true, "top": true, "htop": true,
	}
	if interactiveBins[first] {
		return fmt.Sprintf("Command %q opens an interactive full-screen TUI that will hang stdin; use a non-interactive alternative.", first)
	}
	if first == "git" && len(fields) >= 2 && fields[1] == "commit" {
		hasMsg := strings.Contains(trimmed, " -m ") || strings.Contains(trimmed, " -m\"") ||
			strings.Contains(trimmed, " --message") || strings.Contains(trimmed, " --no-edit") ||
			strings.Contains(trimmed, " -F ") || strings.Contains(trimmed, " -am ")
		if !hasMsg {
			return "`git commit` without `-m`/`--no-edit` opens an interactive editor and hangs; pass `-m \"...\"`."
		}
	}
	if first == "git" && len(fields) >= 2 && fields[1] == "rebase" && (strings.Contains(trimmed, " -i") || strings.Contains(trimmed, " --interactive")) {
		return "Interactive `git rebase -i` requires a TTY editor and will hang."
	}
	return ""
}
