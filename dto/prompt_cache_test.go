package dto

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestExplicitCacheTargetScope(t *testing.T) {
	const body = `{"model":"gpt-5.5","prompt_cache_key":"keep","prompt_cache_options":{"mode":"explicit"},"input":[{"role":"user","content":[{"type":"input_text","text":"x","prompt_cache_breakpoint":{"mode":"explicit"}}]},{"type":"function_call_output","output":[{"type":"application","prompt_cache_breakpoint":{"mode":"explicit"}}]}]}`
	for _, target := range []string{"https://api.openai.com/v1/responses", "https://chatgpt.com/backend-api/codex/responses"} {
		filtered, err := FilterPromptCacheHints([]byte(body), target)
		require.NoError(t, err)
		doc := gjson.ParseBytes(filtered)
		require.False(t, doc.Get("prompt_cache_options").Exists())
		require.False(t, doc.Get("input.0.content.0.prompt_cache_breakpoint").Exists())
		require.True(t, doc.Get("input.1.output.0.prompt_cache_breakpoint").Exists())
		require.Equal(t, "keep", doc.Get("prompt_cache_key").Str)
	}
	for _, pair := range [][2]string{{"gpt-6.3-astra", "api.openai.com"}, {"gpt-5.5", "vendor.invalid"}, {"gpt-5.5-custom", "api.openai.com"}} {
		input := strings.Replace(body, "gpt-5.5", pair[0], 1)
		filtered, err := FilterPromptCacheHints([]byte(input), "https://"+pair[1]+"/v1/responses")
		require.NoError(t, err)
		require.Equal(t, input, string(filtered))
	}
	_, err := FilterPromptCacheHints([]byte(`{"model":"gpt-5.5","prompt_cache_options":{"prewarm":true}}`), "https://api.openai.com/v1/responses")
	require.Error(t, err)
}
