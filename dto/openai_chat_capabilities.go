package dto

import (
	"strings"
	"time"
)

type OpenAIChatCapabilities struct {
	UseMaxCompletionTokens bool
	UseDeveloperRole       bool
	SupportsTemperature    bool
	SupportsTopP           bool
	SupportsLogProbs       bool
}

// Unknown models do not inherit restrictions from future GPT generations.
func GetOpenAIChatCapabilities(model, effort string) OpenAIChatCapabilities {
	c := OpenAIChatCapabilities{SupportsTemperature: true, SupportsTopP: true, SupportsLogProbs: true}
	if IsOpenAIReasoningOModel(model) {
		c.UseMaxCompletionTokens = true
		c.UseDeveloperRole = !strings.HasPrefix(model, "o1-mini") && !strings.HasPrefix(model, "o1-preview")
		c.SupportsTemperature = false
		return c
	}
	gpt5 := model == "gpt-5" || strings.HasPrefix(model, "gpt-5-") || strings.HasPrefix(model, "gpt-5.")
	gpt6Sampling := isOpenAIChatSnapshot(model, "gpt-6-sol") || isOpenAIChatSnapshot(model, "gpt-6-luna")
	terra := isOpenAIChatSnapshot(model, "gpt-6.1-terra")
	if !gpt5 && !gpt6Sampling && !terra && !isOpenAIChatSnapshot(model, "gpt-6-astra") &&
		!isOpenAIChatSnapshot(model, "gpt-6.1-sol") && !isOpenAIChatSnapshot(model, "gpt-6.2-sol") &&
		!isOpenAIChatSnapshot(model, "gpt-6.2-astra") && !isOpenAIChatSnapshot(model, "gpt-6.3-astra") {
		return c
	}
	c.UseMaxCompletionTokens = true
	c.UseDeveloperRole = true
	// Terra defaults to reasoning; only an explicit none enables sampling.
	sampling := (gpt6Sampling && (effort == "" || effort == "none")) || (terra && effort == "none")
	if gpt5 && (effort == "" || effort == "none") {
		for _, base := range []string{"gpt-5.1", "gpt-5.2", "gpt-5.4"} {
			if isOpenAIChatSnapshot(model, base) {
				sampling = true
				break
			}
		}
	}
	c.SupportsTemperature = sampling
	c.SupportsTopP = sampling
	c.SupportsLogProbs = sampling
	return c
}

// Unknown aliases are not evidence that an explicit cache marker is unsupported.
func RejectsOpenAIPromptCacheBreakpoints(model string) bool {
	for _, base := range []string{
		"gpt-3.5-turbo", "gpt-3.5-turbo-16k", "gpt-4", "gpt-4-32k", "gpt-4-turbo", "gpt-4o", "gpt-4o-mini", "gpt-4.1", "gpt-4.1-mini", "gpt-4.1-nano", "gpt-4.5-preview",
		"gpt-3.5-turbo-0613", "gpt-3.5-turbo-1106", "gpt-3.5-turbo-0125", "gpt-3.5-turbo-16k-0613", "gpt-4-0613", "gpt-4-32k-0613", "gpt-4-1106-preview", "gpt-4-0125-preview",
		"o1", "o1-mini", "o1-preview", "o1-pro", "o3", "o3-mini", "o3-pro", "o3-deep-research", "o4-mini", "o4-mini-deep-research",
		"gpt-5", "gpt-5-mini", "gpt-5-nano", "gpt-5-pro", "gpt-5-codex", "gpt-5-search-api", "gpt-5-chat-latest", "gpt-5.1-chat-latest", "gpt-5.2-chat-latest", "gpt-5.3-chat-latest",
		"gpt-5.1", "gpt-5.1-codex", "gpt-5.1-codex-mini", "gpt-5.1-codex-max", "gpt-5.2", "gpt-5.2-pro", "gpt-5.2-codex", "gpt-5.3-codex",
		"gpt-5.4", "gpt-5.4-mini", "gpt-5.4-nano", "gpt-5.4-pro", "gpt-5.5", "gpt-5.5-pro",
	} {
		if isOpenAIChatSnapshot(model, base) {
			return true
		}
	}
	return false
}

func isOpenAIChatSnapshot(model, base string) bool {
	if model == base {
		return true
	}
	suffix, ok := strings.CutPrefix(model, base+"-")
	if !ok {
		return false
	}
	_, err := time.Parse(time.DateOnly, suffix)
	return err == nil
}
