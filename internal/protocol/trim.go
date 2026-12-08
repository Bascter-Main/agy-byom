package protocol

import (
	"encoding/json"
	"errors"
	"fmt"

	"agy-byom/internal/config"
)

var ErrContextBudgetExceeded = errors.New("request exceeds model context window")

// TrimGeminiContext clones a request and removes older atomic turns to fit a target.
func TrimGeminiContext(req *GeminiRequest, model config.ModelConfig) (*GeminiRequest, bool, error) {
	if req == nil {
		return nil, false, errors.New("empty gemini request")
	}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, false, fmt.Errorf("clone gemini request: %w", err)
	}
	var clone GeminiRequest
	if err := json.Unmarshal(data, &clone); err != nil {
		return nil, false, fmt.Errorf("clone gemini request: %w", err)
	}
	for i := range req.Contents {
		clone.Contents[i].nonPlainTextJSON = req.Contents[i].nonPlainTextJSON
	}
	if req.SystemInstruction != nil {
		clone.SystemInstruction.nonPlainTextJSON = req.SystemInstruction.nonPlainTextJSON
	}
	if req.SystemInstSnake != nil {
		clone.SystemInstSnake.nonPlainTextJSON = req.SystemInstSnake.nonPlainTextJSON
	}
	if model.ContextWindow <= 0 {
		return &clone, false, nil
	}

	desiredOut := model.DefaultMaxOut
	if desiredOut <= 0 {
		desiredOut = 16384
	}
	if req.GenerationConfig != nil && req.GenerationConfig.MaxOutputTokens > 0 {
		desiredOut = req.GenerationConfig.MaxOutputTokens
	}
	if model.MaxTokens > 0 {
		desiredOut = min(desiredOut, model.MaxTokens)
	}
	margin := min(1024, max(0, model.ContextWindow/20))
	trimReserve := desiredOut
	if trimReserve > model.ContextWindow/2 {
		trimReserve = min(desiredOut, model.ContextWindow/4)
	}
	hardReserve := min(desiredOut, min(1024, model.ContextWindow/4))
	trimBudget := max(0, model.ContextWindow-trimReserve-margin)
	hardBudget := max(0, model.ContextWindow-hardReserve-margin)

	type group struct {
		start, end, tokens int
		drop               bool
	}
	metrics := func(contents []GeminiContent) (chars, images int) {
		for _, content := range contents {
			for _, part := range content.Parts {
				c, i := estimateGeminiPartMetrics(part, 0)
				chars += c
				images += i
			}
		}
		return chars, images
	}
	tokens := func(chars, images int) int {
		if chars > 0 {
			return max(1, chars/4) + images*1024
		}
		return images * 1024
	}
	fixedChars, fixedImages := 0, 0
	if sys := clone.EffectiveSystem(); sys != nil {
		fixedChars, fixedImages = metrics([]GeminiContent{*sys})
	}
	if tools, err := json.Marshal(clone.Tools); err == nil {
		fixedChars += len(tools)
	}
	total := tokens(fixedChars, fixedImages)
	groups := make([]group, 0, len(clone.Contents))
	for i := 0; i < len(clone.Contents); {
		start := i
		content := clone.Contents[i]
		i++
		hasCall := false
		if normalizeRole(content.Role) == "assistant" {
			for _, part := range content.Parts {
				hasCall = hasCall || part.FunctionCall != nil
			}
		}
		if hasCall {
			for i < len(clone.Contents) && normalizeRole(clone.Contents[i].Role) == "user" {
				hasResponse := false
				for _, part := range clone.Contents[i].Parts {
					hasResponse = hasResponse || part.FunctionResponse != nil
				}
				if !hasResponse {
					break
				}
				i++
			}
		}
		chars, images := metrics(clone.Contents[start:i])
		n := tokens(chars, images)
		groups = append(groups, group{start: start, end: i, tokens: n})
		total += n
	}
	if total <= trimBudget {
		return &clone, false, nil
	}
	dropped := false
	for i := 1; i+1 < len(groups) && total > trimBudget; i++ {
		groups[i].drop = true
		dropped = true
		total -= groups[i].tokens
	}
	if len(groups) > 1 && total > trimBudget {
		groups[0].drop = true
		dropped = true
		total -= groups[0].tokens
	}
	if total > hardBudget {
		return nil, false, ErrContextBudgetExceeded
	}
	if dropped {
		contents := make([]GeminiContent, 0, len(clone.Contents))
		for _, g := range groups {
			if !g.drop {
				contents = append(contents, clone.Contents[g.start:g.end]...)
			}
		}
		clone.Contents = contents
	}
	return &clone, dropped, nil
}
