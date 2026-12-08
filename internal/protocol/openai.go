package protocol

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
)

// OpenAIRequest models an OpenAI-compatible /v1/chat/completions request.
type OpenAIRequest struct {
	Model               string               `json:"model"`
	Messages            []OpenAIMessage      `json:"messages"`
	Tools               []OpenAITool         `json:"tools,omitempty"`
	ToolChoice          any                  `json:"tool_choice,omitempty"`
	Stream              bool                 `json:"stream,omitempty"`
	StreamOptions       *OpenAIStreamOptions `json:"stream_options,omitempty"`
	MaxCompletionTokens int                  `json:"max_completion_tokens,omitempty"`
	Temperature         *float64             `json:"temperature,omitempty"`
	TopP                *float64             `json:"top_p,omitempty"`
	Stop                []string             `json:"stop,omitempty"`
	ReasoningEffort     string               `json:"reasoning_effort,omitempty"`
}

type OpenAIStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type OpenAIMessage struct {
	Role             string           `json:"role"` // system, user, assistant, tool
	Content          any              `json:"content,omitempty"`
	ReasoningContent string           `json:"reasoning_content,omitempty"`
	ToolCalls        []OpenAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID       string           `json:"tool_call_id,omitempty"`
	Name             string           `json:"name,omitempty"`
}

type OpenAIContentPart struct {
	Type     string          `json:"type"`
	Text     string          `json:"text,omitempty"`
	ImageURL *OpenAIImageURL `json:"image_url,omitempty"`
}

type OpenAIImageURL struct {
	URL string `json:"url"`
}

type OpenAITool struct {
	Type     string         `json:"type"` // "function"
	Function OpenAIFunction `json:"function"`
}

type OpenAIFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type OpenAIToolCall struct {
	Index    *int               `json:"index,omitempty"`
	ID       string             `json:"id,omitempty"`
	Type     string             `json:"type,omitempty"` // "function"
	Function OpenAIFunctionCall `json:"function"`
}

type OpenAIFunctionCall struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}

type OpenAIResponse struct {
	ID      string         `json:"id"`
	Model   string         `json:"model"`
	Choices []OpenAIChoice `json:"choices"`
	Usage   *OpenAIUsage   `json:"usage,omitempty"`
	Error   *OpenAIError   `json:"error,omitempty"`
}

// OpenAIError models the error object providers emit either as a unary error
// body or as a mid-stream `data: {"error":{...}}` event (rate limit, content
// filter, upstream crash). Code may be a string or a number depending on the
// provider, so it is kept as any.
type OpenAIError struct {
	Message string `json:"message"`
	Type    string `json:"type,omitempty"`
	Code    any    `json:"code,omitempty"`
}

func (e *OpenAIError) Error() string {
	msg := strings.TrimSpace(e.Message)
	if msg == "" {
		msg = "unknown upstream error"
	}
	if e.Type != "" {
		return fmt.Sprintf("%s: %s", e.Type, msg)
	}
	return msg
}

type OpenAIChoice struct {
	Index        int            `json:"index"`
	Message      *OpenAIRespMsg `json:"message,omitempty"`
	Delta        *OpenAIRespMsg `json:"delta,omitempty"`
	FinishReason string         `json:"finish_reason,omitempty"`
}

type OpenAIRespMsg struct {
	Role             string           `json:"role,omitempty"`
	Content          string           `json:"content,omitempty"`
	ReasoningContent string           `json:"reasoning_content,omitempty"`
	Reasoning        string           `json:"reasoning,omitempty"`
	ToolCalls        []OpenAIToolCall `json:"tool_calls,omitempty"`
}

type OpenAIUsage struct {
	PromptTokens         int                  `json:"prompt_tokens"`
	CompletionTokens     int                  `json:"completion_tokens"`
	TotalTokens          int                  `json:"total_tokens"`
	PromptTokensDetails  *OpenAIPromptDetails `json:"prompt_tokens_details,omitempty"`
	PromptCacheHitTokens int                  `json:"prompt_cache_hit_tokens,omitempty"`
}

type OpenAIPromptDetails struct {
	CachedTokens int `json:"cached_tokens"`
}

// GeminiToOpenAI translates a Gemini GenerateContentRequest to an OpenAI-compatible
// /v1/chat/completions payload (text, multimodal images, tool calls, reasoning effort).
func GeminiToOpenAI(req *GeminiRequest, opts TranslateOptions) (*OpenAIRequest, error) {
	if req == nil {
		return nil, fmt.Errorf("empty gemini request")
	}

	maxOut := resolveMaxOutputTokens(req, opts)
	toolCtx := NewToolResponseContext(req)
	cache := opts.ReplayCache
	if cache == nil {
		cache = DefaultReplayCache
	}

	out := &OpenAIRequest{
		Model:               opts.Model.ID,
		Stream:              opts.Stream,
		MaxCompletionTokens: maxOut,
	}
	if opts.Stream {
		out.StreamOptions = &OpenAIStreamOptions{IncludeUsage: true}
	}

	// 1. Keep the IDE instruction before model-specific guidance.
	var systemTexts []string
	if sys := req.EffectiveSystem(); sys != nil {
		for _, p := range sys.Parts {
			if strings.TrimSpace(p.Text) != "" {
				systemTexts = append(systemTexts, p.Text)
			}
		}
	}
	if prompt := strings.TrimSpace(opts.Model.SystemPrompt); prompt != "" {
		systemTexts = append(systemTexts, prompt)
	}
	if len(systemTexts) > 0 {
		out.Messages = append(out.Messages, OpenAIMessage{Role: "system", Content: strings.Join(systemTexts, "\n\n")})
	}

	// 2. Tools & tool_choice (only emit tool_choice when tools are present)
	toolChoiceNone := false
	var desiredToolChoice any
	if req.ToolConfig != nil && req.ToolConfig.FunctionCallingConfig != nil {
		switch strings.ToUpper(strings.TrimSpace(req.ToolConfig.FunctionCallingConfig.Mode)) {
		case "NONE":
			toolChoiceNone = true
			desiredToolChoice = "none"
		case "ANY":
			allowed := req.ToolConfig.FunctionCallingConfig.AllowedFunctionNames
			if len(allowed) == 1 {
				desiredToolChoice = map[string]any{"type": "function", "function": map[string]any{"name": allowed[0]}}
			} else {
				desiredToolChoice = "required"
			}
		case "AUTO":
			desiredToolChoice = "auto"
		}
	}
	if opts.Model.SupportsTools && !toolChoiceNone {
		for _, t := range req.Tools {
			for _, fn := range t.FunctionDeclarations {
				if strings.TrimSpace(fn.Name) == "" {
					continue
				}
				schema := normalizeJSONSchema(fn.EffectiveParameters())
				if schema == nil {
					schema = map[string]any{"type": "object", "properties": map[string]any{}}
				}
				out.Tools = append(out.Tools, OpenAITool{
					Type: "function",
					Function: OpenAIFunction{
						Name:        fn.Name,
						Description: fn.Description,
						Parameters:  schema,
					},
				})
			}
		}
	}
	if len(out.Tools) > 0 && desiredToolChoice != nil {
		out.ToolChoice = desiredToolChoice
	}

	// 3. Conversation contents -> OpenAI messages
	pendingCalls := map[string][]string{}
	callSeq := 0
	for msgIdx, c := range req.Contents {
		role := normalizeRole(c.Role)
		var textParts []string
		var thoughtParts []string
		var multiParts []OpenAIContentPart
		var toolCalls []OpenAIToolCall
		var toolMsgs []OpenAIMessage
		hasMedia := false
		var addVisiblePart func(GeminiPart, int)
		addVisiblePart = func(p GeminiPart, depth int) {
			addText := func(text string) {
				textParts = append(textParts, text)
				multiParts = append(multiParts, OpenAIContentPart{Type: "text", Text: text})
			}
			switch {
			case p.Thought:
				return
			case p.FunctionResponse != nil:
				if len(p.FunctionResponse.Response) > 0 {
					addText(serializeToolResponse(p.FunctionResponse.Response))
				}
				if depth < 4 {
					for _, nested := range p.FunctionResponse.Parts {
						addVisiblePart(nested, depth+1)
					}
				}
			case p.InlineData != nil && isMimePrefix(p.InlineData.MimeType, "image/") && opts.Model.SupportsMedia("image"):
				hasMedia = true
				multiParts = append(multiParts, OpenAIContentPart{Type: "image_url", ImageURL: &OpenAIImageURL{URL: fmt.Sprintf("data:%s;base64,%s", p.InlineData.MimeType, p.InlineData.Data)}})
			case p.InlineData != nil:
				addText(fmt.Sprintf("[Attached inline media (%s) — not supported by selected model or transport]", p.InlineData.MimeType))
			case p.FileData != nil && strings.TrimSpace(p.FileData.FileURI) == "":
				return
			case p.FileData != nil && isMimePrefix(p.FileData.MimeType, "image/") && opts.Model.SupportsMedia("image") && strings.TrimSpace(p.FileData.FileURI) != "":
				hasMedia = true
				multiParts = append(multiParts, OpenAIContentPart{Type: "image_url", ImageURL: &OpenAIImageURL{URL: p.FileData.FileURI}})
			case p.FileData != nil:
				addText(fmt.Sprintf("[Attached file (%s) — not supported by selected model or transport]", p.FileData.MimeType))
			case p.Text != "":
				addText(p.Text)
			}
		}

		for partIdx, p := range c.Parts {
			switch {
			case p.Thought:
				if role == "assistant" && p.Text != "" {
					thoughtParts = append(thoughtParts, p.Text)
				}
				continue
			case p.FunctionCall != nil:
				callSeq++
				cid := strings.TrimSpace(p.FunctionCall.ID)
				if cid == "" {
					cid = deterministicToolID(msgIdx, partIdx, callSeq, p.FunctionCall.Name)
				}
				pendingCalls[p.FunctionCall.Name] = append(pendingCalls[p.FunctionCall.Name], cid)
				argBytes, _ := json.Marshal(p.FunctionCall.Args)
				if len(argBytes) == 0 || string(argBytes) == "null" {
					argBytes = []byte("{}")
				}
				toolCalls = append(toolCalls, OpenAIToolCall{
					ID:   cid,
					Type: "function",
					Function: OpenAIFunctionCall{
						Name:      p.FunctionCall.Name,
						Arguments: string(argBytes),
					},
				})
			case p.FunctionResponse != nil:
				cid := strings.TrimSpace(p.FunctionResponse.ID)
				if cid == "" {
					q := pendingCalls[p.FunctionResponse.Name]
					if len(q) > 0 {
						cid = q[0]
						pendingCalls[p.FunctionResponse.Name] = q[1:]
					} else {
						callSeq++
						cid = deterministicToolID(msgIdx, partIdx, callSeq, p.FunctionResponse.Name)
					}
				}
				toolMsgs = append(toolMsgs, OpenAIMessage{
					Role:       "tool",
					ToolCallID: cid,
					Name:       p.FunctionResponse.Name,
					Content:    serializeToolResponse(p.FunctionResponse.Response),
				})
				for _, nested := range p.FunctionResponse.Parts {
					addVisiblePart(nested, 1)
				}
			default:
				addVisiblePart(p, 0)
			}
		}

		if len(toolCalls) > 0 {
			msg := OpenAIMessage{Role: "assistant", ToolCalls: toolCalls, ReasoningContent: strings.Join(thoughtParts, "")}
			if role == "assistant" && msg.ReasoningContent == "" {
				for _, tc := range toolCalls {
					args := NormalizeOutgoingToolCall(tc.Function.Name, decodeToolArgs(tc.Function.Arguments), toolCtx)
					if thought := cache.lookupOpenAIReasoning(toolCtx.SessionScope, opts.TargetRef, tc.ID, tc.Function.Name, args); thought != "" {
						msg.ReasoningContent = thought
						break
					}
				}
			}
			if len(toolMsgs) == 0 && len(textParts) > 0 {
				msg.Content = strings.Join(textParts, "\n")
			}
			out.Messages = append(out.Messages, msg)
		}
		if len(toolMsgs) > 0 {
			out.Messages = append(out.Messages, toolMsgs...)
			role = "user"
		}
		if len(toolCalls) == 0 || len(toolMsgs) > 0 {
			if hasMedia {
				out.Messages = append(out.Messages, OpenAIMessage{Role: role, Content: multiParts})
			} else if len(textParts) > 0 {
				out.Messages = append(out.Messages, OpenAIMessage{Role: role, Content: strings.Join(textParts, "\n")})
			}
		}
	}

	out.Messages = sanitizeOpenAIMessages(out.Messages)

	if req.GenerationConfig != nil {
		out.Temperature = req.GenerationConfig.Temperature
		out.TopP = req.GenerationConfig.TopP
		if len(req.GenerationConfig.StopSequences) > 0 {
			out.Stop = req.GenerationConfig.StopSequences
		}
	}

	if opts.Model.Reasoning && !thinkingOff(opts.Model.Thinking.Mode) {
		effort := strings.ToLower(strings.TrimSpace(opts.EffortOverride))
		if effort == "" && req.GenerationConfig != nil && req.GenerationConfig.ThinkingConfig != nil {
			effort = strings.ToLower(strings.TrimSpace(req.GenerationConfig.ThinkingConfig.ThinkingLevel))
		}
		if effort == "" {
			effort = strings.ToLower(strings.TrimSpace(opts.Model.Thinking.DefaultLevel))
		}
		if effort != "" && !thinkingOff(effort) {
			out.ReasoningEffort = mapOpenAIEffort(effort)
		}
	}

	return out, nil
}

func mapOpenAIEffort(effort string) string {
	switch strings.ToLower(strings.TrimSpace(effort)) {
	case "minimal", "low":
		return "low"
	case "medium":
		return "medium"
	case "high", "xhigh", "max", "ultra":
		return "high"
	default:
		return "high"
	}
}

// ValidateOpenAIUnary reports an error when a non-stream OpenAI response body
// carries an upstream error object instead of a completion. Callers decoding a
// unary response must check this before OpenAIUnaryToGemini, otherwise an error
// body would be translated into an empty STOP answer.
func ValidateOpenAIUnary(resp *OpenAIResponse) error {
	if resp != nil && resp.Error != nil {
		return fmt.Errorf("upstream openai error: %s", resp.Error.Error())
	}
	return nil
}

var (
	dsmlInvokePattern  = regexp.MustCompile(`(?s)<DSML\|invoke name="([^"]+)">(.*?)</DSML\|invoke>`)
	dsmlParamPattern   = regexp.MustCompile(`(?s)<DSML\|parameter name="([^"]+)"(?: string="([^"]+)")?>(.*?)</DSML\|parameter>`)
	dsmlWrapperPattern = regexp.MustCompile(`(?s)<DSML\|tool_calls>(.*?)</DSML\|tool_calls>`)
)

// parseDSMLToolCalls recognizes the provider's text-encoded tool-call fallback.
// Unmatched or incomplete markup is left untouched.
func parseDSMLToolCalls(text string) (string, []GeminiFunctionCall) {
	matches := dsmlInvokePattern.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return text, nil
	}
	var clean strings.Builder
	var calls []GeminiFunctionCall
	last := 0
	for _, match := range matches {
		clean.WriteString(text[last:match[0]])
		name := text[match[2]:match[3]]
		body := text[match[4]:match[5]]
		args := map[string]any{}
		for _, param := range dsmlParamPattern.FindAllStringSubmatch(body, -1) {
			value := strings.TrimSpace(param[3])
			var parsed any = value
			if param[2] != "true" {
				if err := json.Unmarshal([]byte(value), &parsed); err != nil {
					parsed = value
				}
			}
			args[param[1]] = parsed
		}
		calls = append(calls, GeminiFunctionCall{Name: name, Args: args})
		last = match[1]
	}
	clean.WriteString(text[last:])
	return dsmlWrapperPattern.ReplaceAllString(clean.String(), "${1}"), calls
}

// OpenAIUnaryToGemini converts a Chat Completions response to Gemini.
// Optional trailing arguments are a *ReplayCache and/or a *ToolResponseContext.
func OpenAIUnaryToGemini(resp *OpenAIResponse, modelLabel string, extras ...any) (*GeminiResponse, UsageSnapshot) {
	toolCtx := firstToolResponseContext(toolContextsFromExtras(extras))
	cache := replayCacheFromExtras(extras)
	if cache == nil {
		cache = DefaultReplayCache
	}
	var sessionScope string
	if toolCtx != nil {
		sessionScope = toolCtx.SessionScope
	}
	var usage UsageSnapshot
	usage.ResponseID = resp.ID
	if resp.Usage != nil {
		usage.InputTokens = resp.Usage.PromptTokens
		usage.OutputTokens = resp.Usage.CompletionTokens
		if resp.Usage.PromptTokensDetails != nil && resp.Usage.PromptTokensDetails.CachedTokens > 0 {
			usage.CacheReadTokens = resp.Usage.PromptTokensDetails.CachedTokens
		} else if resp.Usage.PromptCacheHitTokens > 0 {
			usage.CacheReadTokens = resp.Usage.PromptCacheHitTokens
		}
		if usage.CacheReadTokens > 0 && usage.InputTokens >= usage.CacheReadTokens {
			usage.InputTokens -= usage.CacheReadTokens
		}
	}

	var parts []GeminiPart
	finish := "STOP"
	if len(resp.Choices) > 0 {
		ch := resp.Choices[0]
		finish = mapOpenAIFinishReason(ch.FinishReason)
		usage.StopReason = ch.FinishReason
		if ch.Message != nil {
			thought := ch.Message.ReasoningContent
			if thought == "" {
				thought = ch.Message.Reasoning
			}
			if thought != "" {
				parts = append(parts, GeminiPart{Text: thought, Thought: true})
			}
			content := ch.Message.Content
			var dsmlCalls []GeminiFunctionCall
			if len(ch.Message.ToolCalls) == 0 && content != "" {
				content, dsmlCalls = parseDSMLToolCalls(content)
				if len(dsmlCalls) > 0 {
					finish = "STOP"
				}
			}
			if content != "" {
				parts = append(parts, GeminiPart{Text: content})
			}
			for _, fc := range dsmlCalls {
				fc.Args = NormalizeOutgoingToolCall(fc.Name, fc.Args, toolCtx)
				cache.storeOpenAIReasoning(sessionScope, modelLabel, "", fc.Name, fc.Args, thought)
				call := fc
				parts = append(parts, GeminiPart{ThoughtSignature: PlaceholderThoughtSignature, FunctionCall: &call})
			}
			for _, tc := range ch.Message.ToolCalls {
				args := decodeToolArgs(tc.Function.Arguments)
				args = NormalizeOutgoingToolCall(tc.Function.Name, args, toolCtx)
				cache.storeOpenAIReasoning(sessionScope, modelLabel, tc.ID, tc.Function.Name, args, thought)
				parts = append(parts, GeminiPart{
					ThoughtSignature: PlaceholderThoughtSignature,
					FunctionCall: &GeminiFunctionCall{
						ID:   tc.ID,
						Name: tc.Function.Name,
						Args: args,
					},
				})
			}
		}
	}

	return &GeminiResponse{
		ResponseID:   resp.ID,
		ModelVersion: modelLabel,
		Candidates: []GeminiCandidate{{
			Index:        0,
			FinishReason: finish,
			Content:      &GeminiContent{Role: "model", Parts: parts},
		}},
		UsageMetadata: toGeminiUsage(usage),
	}, usage
}

// StreamOpenAIToGemini reads a Chat Completions SSE stream. Optional trailing
// arguments mirror OpenAIUnaryToGemini.
func StreamOpenAIToGemini(src io.Reader, modelLabel string, emitChunk func(*GeminiResponse) error, extras ...any) (UsageSnapshot, error) {
	toolCtx := firstToolResponseContext(toolContextsFromExtras(extras))
	cache := replayCacheFromExtras(extras)
	if cache == nil {
		cache = DefaultReplayCache
	}
	var sessionScope string
	if toolCtx != nil {
		sessionScope = toolCtx.SessionScope
	}
	var usage UsageSnapshot
	type accTool struct {
		id   string
		name string
		args strings.Builder
	}
	tools := map[int]*accTool{}
	var finishReason string
	var allThought strings.Builder
	cacheThought := true
	var pendingPrefix string
	var heldText strings.Builder
	holdingDSML := false
	dsmlDisabled := false
	sawValidEvent := false
	var lastMalformed string

	emitText := func(text string) error {
		if text == "" {
			return nil
		}
		return emitChunk(&GeminiResponse{
			ResponseID: usage.ResponseID, ModelVersion: modelLabel,
			Candidates: []GeminiCandidate{{Index: 0, Content: &GeminiContent{Role: "model", Parts: []GeminiPart{{Text: text}}}}},
		})
	}

	holdDSML := func(text string) error {
		const maxDSMLBytes = 4 << 20
		if len(text) > maxDSMLBytes-heldText.Len() {
			if err := emitText(heldText.String()); err != nil {
				return err
			}
			heldText.Reset()
			holdingDSML = false
			dsmlDisabled = true
			return emitText(text)
		}
		heldText.WriteString(text)
		return nil
	}

	scanner := bufio.NewScanner(src)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" {
			continue
		}
		if payload == "[DONE]" {
			break
		}

		var ev OpenAIResponse
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			// Skip a malformed line, but remember it: if the entire stream
			// carries no valid chunk we must fail instead of emitting STOP.
			lastMalformed = payload
			continue
		}
		sawValidEvent = true
		if ev.Error != nil {
			return usage, fmt.Errorf("upstream openai stream error: %s", ev.Error.Error())
		}
		if ev.ID != "" {
			usage.ResponseID = ev.ID
		}
		if ev.Usage != nil {
			usage.InputTokens = ev.Usage.PromptTokens
			usage.OutputTokens = ev.Usage.CompletionTokens
			if ev.Usage.PromptTokensDetails != nil && ev.Usage.PromptTokensDetails.CachedTokens > 0 {
				usage.CacheReadTokens = ev.Usage.PromptTokensDetails.CachedTokens
			} else if ev.Usage.PromptCacheHitTokens > 0 {
				usage.CacheReadTokens = ev.Usage.PromptCacheHitTokens
			}
			if usage.CacheReadTokens > 0 && usage.InputTokens >= usage.CacheReadTokens {
				usage.InputTokens -= usage.CacheReadTokens
			}
		}
		if len(ev.Choices) == 0 {
			continue
		}
		ch := ev.Choices[0]
		if ch.FinishReason != "" {
			finishReason = ch.FinishReason
			usage.StopReason = ch.FinishReason
		}
		if ch.Delta == nil {
			continue
		}

		thought := ch.Delta.ReasoningContent
		if thought == "" {
			thought = ch.Delta.Reasoning
		}
		if thought != "" {
			if cacheThought {
				if len(thought) > maxOpenAIReasoningBytes-allThought.Len() {
					allThought.Reset()
					cacheThought = false
				} else {
					allThought.WriteString(thought)
				}
			}
			if err := emitChunk(&GeminiResponse{
				ResponseID:   usage.ResponseID,
				ModelVersion: modelLabel,
				Candidates: []GeminiCandidate{{
					Index:   0,
					Content: &GeminiContent{Role: "model", Parts: []GeminiPart{{Text: thought, Thought: true}}},
				}},
			}); err != nil {
				return usage, err
			}
		}
		if len(ch.Delta.ToolCalls) > 0 && !dsmlDisabled {
			pending := pendingPrefix
			if holdingDSML {
				pending = heldText.String()
			}
			if err := emitText(pending); err != nil {
				return usage, err
			}
			pendingPrefix = ""
			heldText.Reset()
			holdingDSML = false
			dsmlDisabled = true
		}
		if ch.Delta.Content != "" {
			if dsmlDisabled {
				if err := emitText(ch.Delta.Content); err != nil {
					return usage, err
				}
			} else if holdingDSML {
				if err := holdDSML(ch.Delta.Content); err != nil {
					return usage, err
				}
			} else {
				const marker = "<DSML|"
				text := pendingPrefix + ch.Delta.Content
				end := len(text)
				if index := strings.Index(text, marker); index >= 0 {
					pendingPrefix = ""
					holdingDSML = true
					if err := emitText(text[:index]); err != nil {
						return usage, err
					}
					if err := holdDSML(text[index:]); err != nil {
						return usage, err
					}
				} else {
					for n := min(len(marker)-1, len(text)); n > 0; n-- {
						if strings.HasSuffix(text, marker[:n]) {
							end -= n
							break
						}
					}
					pendingPrefix = text[end:]
					if err := emitText(text[:end]); err != nil {
						return usage, err
					}
				}
			}
		}
		for i, tc := range ch.Delta.ToolCalls {
			idx := i
			if tc.Index != nil {
				idx = *tc.Index
			}
			at, ok := tools[idx]
			if !ok {
				at = &accTool{}
				tools[idx] = at
			}
			if tc.ID != "" {
				at.id = tc.ID
			}
			if tc.Function.Name != "" {
				at.name = tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				at.args.WriteString(tc.Function.Arguments)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return usage, err
	}
	if !sawValidEvent {
		// The stream ended without a single parseable chunk (only malformed
		// JSON, comments/keepalives, or nothing at all). Emitting a STOP here
		// would report an empty truncated answer as a successful completion.
		if lastMalformed != "" {
			return usage, fmt.Errorf("upstream openai stream contained no valid JSON chunks (last malformed payload: %s)", truncate(lastMalformed, 200))
		}
		return usage, fmt.Errorf("upstream openai stream ended without any valid chunks")
	}

	// The candidate tail is retained until the provider finishes: a native tool
	// call takes precedence over DSML, and incomplete markers remain plain text.
	tail := pendingPrefix
	if holdingDSML {
		tail = heldText.String()
	}
	var dsmlCalls []GeminiFunctionCall
	if len(tools) == 0 && holdingDSML {
		tail, dsmlCalls = parseDSMLToolCalls(tail)
		if len(dsmlCalls) > 0 {
			finishReason = "stop"
		}
	}
	if err := emitText(tail); err != nil {
		return usage, err
	}
	for _, fc := range dsmlCalls {
		fc.Args = NormalizeOutgoingToolCall(fc.Name, fc.Args, toolCtx)
		cache.storeOpenAIReasoning(sessionScope, modelLabel, "", fc.Name, fc.Args, allThought.String())
		call := fc
		if err := emitChunk(&GeminiResponse{
			ResponseID: usage.ResponseID, ModelVersion: modelLabel,
			Candidates: []GeminiCandidate{{Index: 0, Content: &GeminiContent{Role: "model", Parts: []GeminiPart{{ThoughtSignature: PlaceholderThoughtSignature, FunctionCall: &call}}}}},
		}); err != nil {
			return usage, err
		}
	}

	// Emit assembled tool calls in sorted index order before final stop chunk
	indices := make([]int, 0, len(tools))
	for idx := range tools {
		indices = append(indices, idx)
	}
	sort.Ints(indices)
	for _, idx := range indices {
		at := tools[idx]
		if at == nil || at.name == "" {
			continue
		}
		args := decodeToolArgs(at.args.String())
		args = NormalizeOutgoingToolCall(at.name, args, toolCtx)
		cache.storeOpenAIReasoning(sessionScope, modelLabel, at.id, at.name, args, allThought.String())
		if err := emitChunk(&GeminiResponse{
			ResponseID:   usage.ResponseID,
			ModelVersion: modelLabel,
			Candidates: []GeminiCandidate{{
				Index: 0,
				Content: &GeminiContent{
					Role: "model",
					Parts: []GeminiPart{{
						ThoughtSignature: PlaceholderThoughtSignature,
						FunctionCall:     &GeminiFunctionCall{ID: at.id, Name: at.name, Args: args},
					}},
				},
			}},
		}); err != nil {
			return usage, err
		}
	}

	// Final stop + usage chunk
	if err := emitChunk(&GeminiResponse{
		ResponseID:   usage.ResponseID,
		ModelVersion: modelLabel,
		Candidates: []GeminiCandidate{{
			Index:        0,
			FinishReason: mapOpenAIFinishReason(finishReason),
			Content:      &GeminiContent{Role: "model", Parts: []GeminiPart{}},
		}},
		UsageMetadata: toGeminiUsage(usage),
	}); err != nil {
		return usage, err
	}
	return usage, nil
}

func mapOpenAIFinishReason(reason string) string {
	switch reason {
	case "length":
		return "MAX_TOKENS"
	default:
		return "STOP"
	}
}

// sanitizeOpenAIMessages enforces OpenAI tool-call pairing invariants after context
// truncation/summarization: every role:"tool" message must answer an immediately
// preceding assistant message's tool_calls, and dangling tool_calls are converted to prose.
func sanitizeOpenAIMessages(messages []OpenAIMessage) []OpenAIMessage {
	if len(messages) == 0 {
		return messages
	}
	activeIDs := map[string]bool{}
	valid := make([]bool, len(messages))
	matchedIDs := map[string]bool{}

	for i, m := range messages {
		switch m.Role {
		case "assistant":
			activeIDs = map[string]bool{}
			for _, tc := range m.ToolCalls {
				if tc.ID != "" {
					activeIDs[tc.ID] = true
				}
			}
			valid[i] = true
		case "tool":
			if m.ToolCallID != "" && activeIDs[m.ToolCallID] {
				valid[i] = true
				matchedIDs[m.ToolCallID] = true
			}
		default:
			activeIDs = map[string]bool{}
			valid[i] = true
		}
	}

	out := make([]OpenAIMessage, 0, len(messages))
	for i, m := range messages {
		if m.Role == "tool" && !valid[i] {
			txt := ""
			if s, ok := m.Content.(string); ok {
				txt = s
			} else {
				raw, _ := json.Marshal(m.Content)
				txt = string(raw)
			}
			out = append(out, OpenAIMessage{
				Role:    "user",
				Content: "[Earlier tool result]\n" + truncate(txt, 8000),
			})
			continue
		}
		if m.Role == "assistant" && len(m.ToolCalls) > 0 {
			var kept []OpenAIToolCall
			var notes []string
			for _, tc := range m.ToolCalls {
				if matchedIDs[tc.ID] {
					kept = append(kept, tc)
				} else {
					notes = append(notes, fmt.Sprintf("[Earlier tool call %s(%s)]", tc.Function.Name, truncate(tc.Function.Arguments, 2000)))
				}
			}
			m.ToolCalls = kept
			if len(m.ToolCalls) == 0 {
				m.ReasoningContent = ""
			}
			if len(notes) > 0 {
				prefix := strings.Join(notes, "\n")
				if s, ok := m.Content.(string); ok && strings.TrimSpace(s) != "" {
					m.Content = prefix + "\n" + s
				} else if m.Content == nil {
					m.Content = prefix
				}
			}
			if len(m.ToolCalls) == 0 && (m.Content == nil || m.Content == "") {
				continue
			}
		}
		out = append(out, m)
	}
	return out
}
