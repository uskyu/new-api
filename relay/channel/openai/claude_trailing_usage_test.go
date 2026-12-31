package openai

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestClaudeChatPendingFinish(t *testing.T) {
	c, _, info, w := responsesStreamFixture(t, "")
	info.RelayFormat = types.RelayFormatClaude
	push := func(data string) {
		t.Helper()
		require.NoError(t, HandleStreamFormat(c, info, data, false, false))
	}
	push(`{"choices":[{"delta":{"content":"first"}}],"usage":{"prompt_tokens":11,"prompt_tokens_details":{"cached_tokens":3}}}`)
	push(`{"choices":[{"delta":{"content":"last"},"finish_reason":"length"}]}`)
	require.Contains(t, w.Body.String(), `"text":"last"`)
	require.NotContains(t, w.Body.String(), "event: message_delta\n")
	require.NotContains(t, w.Body.String(), "event: message_stop\n")
	push(`{"choices":[],"usage":{"completion_tokens":4}}`)
	push(`{"choices":[],"usage":{"completion_tokens":4}}`)
	body := w.Body.String()
	require.Equal(t, 1, strings.Count(body, "event: message_stop\n"))
	_, tail, _ := strings.Cut(body, "event: message_delta\n")
	require.Contains(t, tail, `"stop_reason":"max_tokens"`)
	require.Contains(t, tail, `"input_tokens":11`)
	require.Contains(t, tail, `"output_tokens":4`)
	require.Contains(t, tail, `"cache_read_input_tokens":3`)
}

func TestClaudeChatUsageEndGuards(t *testing.T) {
	const text = `data: {"choices":[{"delta":{"content":"part"}}]}` + "\n\n"
	const finish = `data: {"choices":[{"delta":{},"finish_reason":"stop"}]}` + "\n\n"
	const usage = `data: {"choices":[],"usage":{"prompt_tokens":11,"completion_tokens":4}}` + "\n\n"
	const done = "data: [DONE]\n\n"
	for _, tc := range []struct {
		name, body string
		complete   bool
	}{
		{"finish without usage", text + finish + done, true},
		{"explicit stop before EOF", text + finish, true},
		{"usage before finish", text + usage + finish + done, true},
		{"done without finish", text + usage + done, true},
		{"usage before bare EOF", text + usage, false},
		{"error after finish", text + finish + `data: {"error":{"message":"failed"}}` + "\n\n" + done, false},
		{"bad trailer after finish", text + finish + "data: not-json\n\n" + done, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, resp, info, w := responsesStreamFixture(t, tc.body)
			info.RelayFormat = types.RelayFormatClaude
			_, apiErr := OaiStreamHandler(c, info, resp)
			require.Nil(t, apiErr)
			if tc.complete {
				require.Equal(t, 1, strings.Count(w.Body.String(), "event: message_stop\n"))
				if strings.Contains(tc.body, usage) {
					require.Contains(t, w.Body.String(), `"output_tokens":4`)
				}
			} else {
				require.NotContains(t, w.Body.String(), "event: message_stop\n")
				require.Contains(t, w.Body.String(), "event: error\n")
			}
		})
	}
}

func TestClaudeResponsesTerminalWithUsage(t *testing.T) {
	body := `data: {"type":"response.created","response":{"id":"resp_test"}}

data: {"type":"response.output_text.delta","delta":"ok"}

data: {"type":"response.completed","response":{"id":"resp_test","status":"completed","usage":{"input_tokens":11,"output_tokens":4,"total_tokens":15}}}

`
	c, resp, info, w := responsesStreamFixture(t, body)
	info.RelayFormat = types.RelayFormatClaude
	usage, apiErr := OaiResponsesToChatStreamHandler(c, info, resp)
	require.Nil(t, apiErr)
	require.Equal(t, 15, usage.TotalTokens)
	require.Equal(t, 1, strings.Count(w.Body.String(), "event: message_stop\n"))
	_, tail, _ := strings.Cut(w.Body.String(), "event: message_delta\n")
	require.Contains(t, tail, `"input_tokens":11`)
	require.Contains(t, tail, `"output_tokens":4`)
}

func TestClaudeChatTrailingUsage(t *testing.T) {
	const (
		text  = `data: {"id":"chat-1","model":"gpt-test","choices":[{"delta":{"content":"first"}}]}` + "\n\n"
		stop  = `data: {"choices":[{"delta":{"content":"last"},"finish_reason":"stop"}]}` + "\n\n"
		usage = `data: {"choices":[],"usage":{"prompt_tokens":11,"completion_tokens":4,"total_tokens":15}}` + "\n\n"
		done  = "data: [DONE]\n\n"
	)
	for _, tc := range []struct {
		name, body, reason string
	}{
		{"split", text + stop + usage + done, "end_turn"},
		{"split before EOF", text + stop + usage, "end_turn"},
		{"same frame", text + `data: {"choices":[{"delta":{"content":"last"},"finish_reason":"stop"}],"usage":{"prompt_tokens":11,"completion_tokens":4,"total_tokens":15}}` + "\n\n" + done, "end_turn"},
		{"intermediate usage", text + `data: {"choices":[],"usage":{"completion_tokens":1}}` + "\n\n" + stop + usage + done, "end_turn"},
		{"length", text + strings.Replace(stop, `"stop"`, `"length"`, 1) + usage + done, "max_tokens"},
		{"tool", `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"lookup","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}` + "\n\n" + usage + done, "tool_use"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, resp, info, w := responsesStreamFixture(t, tc.body)
			info.RelayFormat = types.RelayFormatClaude
			billed, apiErr := OaiStreamHandler(c, info, resp)
			require.Nil(t, apiErr)
			require.NotNil(t, billed)
			require.Equal(t, 11, billed.PromptTokens)
			require.Equal(t, 4, billed.CompletionTokens)
			body := w.Body.String()
			for _, event := range []string{"message_start", "message_delta", "message_stop"} {
				require.Equal(t, 1, strings.Count(body, "event: "+event+"\n"), body)
			}
			before, tail, _ := strings.Cut(body, "event: message_delta\n")
			if tc.reason != "tool_use" {
				require.Contains(t, before, `"text":"first"`)
				require.Contains(t, before, `"text":"last"`)
			}
			require.Contains(t, tail, "event: message_stop\n")
			_, data, _ := strings.Cut(tail, "data: ")
			line, _, _ := strings.Cut(data, "\n")
			delta := gjson.Parse(line)
			t.Logf("reason=%s client=%s/%s billed=%d/%d", delta.Get("delta.stop_reason"), delta.Get("usage.input_tokens"), delta.Get("usage.output_tokens"), billed.PromptTokens, billed.CompletionTokens)
			require.Equal(t, tc.reason, delta.Get("delta.stop_reason").Str)
			require.EqualValues(t, 11, delta.Get("usage.input_tokens").Int())
			require.EqualValues(t, 4, delta.Get("usage.output_tokens").Int())
		})
	}
}
