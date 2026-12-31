package dto

import (
	"bytes"
	"fmt"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/types"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Filter only explicit cache hints rejected by a known final destination.
// Never recurse into arbitrary tool output JSON, schemas or extension fields.
func FilterPromptCacheHints(body []byte, target string) ([]byte, error) {
	if !bytes.Contains(body, []byte("prompt_cache_options")) && !bytes.Contains(body, []byte("prompt_cache_breakpoint")) {
		return body, nil
	}
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "https" || u.Port() != "" && u.Port() != "443" {
		return body, nil
	}
	path := strings.TrimSuffix(u.EscapedPath(), "/")
	switch strings.ToLower(u.Hostname()) {
	case "chatgpt.com":
		if path != "/backend-api/codex/responses" && path != "/backend-api/codex/responses/compact" {
			return body, nil
		}
	case "api.openai.com":
		if path != "/v1/responses" && path != "/v1/responses/compact" && path != "/v1/chat/completions" {
			return body, nil
		}
		if !RejectsOpenAIPromptCacheBreakpoints(gjson.GetBytes(body, "model").Str) {
			return body, nil
		}
	default:
		return body, nil
	}
	var remove []string
	if options := gjson.GetBytes(body, "prompt_cache_options"); options.IsObject() {
		if warm := options.Get("prewarm"); warm.Exists() && warm.Type != gjson.False {
			return nil, types.InputError("cache prewarming is not supported on this endpoint")
		}
		known := true
		options.ForEach(func(k, v gjson.Result) bool {
			switch k.Str {
			case "mode", "ttl", "comparison_response_id", "prewarm":
			default:
				known = false
			}
			return known
		})
		if known {
			remove = append(remove, "prompt_cache_options")
		}
	}
	key := "input"
	if path == "/v1/chat/completions" {
		key = "messages"
	}
	if bytes.Contains(body, []byte("prompt_cache_breakpoint")) {
		items := gjson.GetBytes(body, key)
		if !items.IsArray() {
			items = gjson.Result{}
		}
		for i, item := range items.Array() {
			prefix := fmt.Sprintf("%s.%d", key, i)
			if key == "input" && item.Get("prompt_cache_breakpoint.mode").Str == "explicit" {
				remove = append(remove, prefix+".prompt_cache_breakpoint")
			}
			field := "content"
			if item.Get("type").Str == "function_call_output" || item.Get("type").Str == "custom_tool_call_output" {
				field = "output"
			}
			parts := item.Get(field)
			if !parts.IsArray() {
				continue
			}
			for j, p := range parts.Array() {
				switch p.Get("type").Str {
				case "input_text", "output_text", "input_image", "input_file", "input_audio", "image_url", "text", "file":
				default:
					continue
				}
				if p.Get("prompt_cache_breakpoint.mode").Str == "explicit" {
					remove = append(remove, fmt.Sprintf("%s.%d.prompt_cache_breakpoint", prefix+"."+field, j))
				}
			}
		}
	}
	for _, p := range remove {
		body, err = sjson.DeleteBytes(body, p)
		if err != nil {
			return nil, err
		}
	}
	return body, nil
}
