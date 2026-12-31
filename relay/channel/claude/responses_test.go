package claude

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestNativeClaudeResponsesRequest(t *testing.T) {
	c, _ := newClaudeStreamTestContext(t)
	info := newClaudeStreamTestInfo()
	info.RelayFormat = types.RelayFormatOpenAIResponses
	var req dto.OpenAIResponsesRequest
	require.NoError(t, common.UnmarshalJsonStr(`{"model":"claude-test","instructions":"sys","stream":true,"temperature":0,"max_output_tokens":123,"input":[{"role":"user","content":[{"type":"input_text","text":"hi"}]},{"type":"function_call","name":"lookup","call_id":"call_a","arguments":"{\"id\":999999999999999999}"},{"type":"function_call_output","call_id":"call_a","output":"found"}],"tools":[{"type":"function","name":"lookup","parameters":{"type":"object"}}]}`, &req))
	converted, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, req)
	require.NoError(t, err)
	raw, err := common.Marshal(converted)
	require.NoError(t, err)
	result := gjson.ParseBytes(raw)
	require.Equal(t, "sys", result.Get("system.0.text").Str)
	require.Equal(t, "0", result.Get("temperature").Raw)
	require.Equal(t, "123", result.Get("max_tokens").Raw)
	require.Equal(t, "999999999999999999", result.Get("messages.1.content.0.input.id").Raw, string(raw))
	require.Equal(t, "call_a", result.Get("messages.2.content.0.tool_use_id").Str)
	for _, bad := range []string{`[{"role":"user","content":[{"type":"input_audio","audio_url":"data:audio/mpeg;base64,YWJj"}]}]`, `[{"type":"function_call_output","call_id":"x","output":"missing"}]`} {
		req.Input = []byte(bad)
		_, err = (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, req)
		require.Error(t, err)
		apiErr := types.NewError(err, types.ErrorCodeConvertRequestFailed)
		require.Equal(t, 400, apiErr.StatusCode)
		require.True(t, types.IsSkipRetryError(apiErr))
	}
}

func TestNativeClaudeResponsesJSON(t *testing.T) {
	c, w := newClaudeStreamTestContext(t)
	info := newClaudeStreamTestInfo()
	info.RelayFormat = types.RelayFormatOpenAIResponses
	body := `{"type":"message","content":[{"type":"thinking","thinking":"reason"},{"type":"text","text":"answer"},{"type":"tool_use","id":"a","name":"lookup","input":{"n":9007199254740993}}],"stop_reason":"tool_use","usage":{"input_tokens":7,"output_tokens":4,"cache_read_input_tokens":9}}`
	resp := &http.Response{Body: io.NopCloser(strings.NewReader(body)), StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}}
	usage, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
	require.Nil(t, apiErr)
	data := gjson.Parse(w.Body.String())
	require.Equal(t, "completed", data.Get("status").Str, w.Body.String())
	require.Equal(t, "answer", data.Get("output.1.content.0.text").Str)
	require.Equal(t, `{"n":9007199254740993}`, data.Get("output.2.arguments").Str)
	require.EqualValues(t, 16, data.Get("usage.input_tokens").Int())
	require.Equal(t, 7, usage.(*dto.Usage).PromptTokens)
}

func TestNativeClaudeResponsesSSE(t *testing.T) {
	start := `data: {"type":"message_start","message":{"id":"m","usage":{"input_tokens":7}}}

data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"answer"}}

data: {"type":"content_block_stop","index":0}

data: {"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"a","name":"lookup","input":{}}}

data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"n\":123}"}}

data: {"type":"content_block_stop","index":1}

`
	finish := `data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":4}}

data: {"type":"message_stop"}

`
	for _, tc := range []struct{ name, body, outcome string }{
		{"complete", start + finish, "completed"},
		{"truncated", strings.Replace(start, `123}`, `123`, 1) + finish, "failed"},
		{"missing_stop", start, "failed"},
		{"length", start + strings.Replace(finish, "tool_use", "max_tokens", 1), "incomplete"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, w := newClaudeStreamTestContext(t)
			info := newClaudeStreamTestInfo()
			info.RelayFormat = types.RelayFormatOpenAIResponses
			info.IsStream = true
			previous := constant.StreamingTimeout
			constant.StreamingTimeout = 30
			t.Cleanup(func() { constant.StreamingTimeout = previous })
			usage, apiErr := (&Adaptor{}).DoResponse(c, &http.Response{Body: io.NopCloser(strings.NewReader(tc.body)), StatusCode: 200}, info)
			require.Nil(t, apiErr)
			require.Equal(t, 7, usage.(*dto.Usage).PromptTokens)
			require.Equal(t, tc.outcome, info.StreamStatus.Responses.Outcome, w.Body.String())
			require.True(t, info.StreamStatus.DownstreamStarted)
			require.Equal(t, 1, strings.Count(w.Body.String(), "event: response."+tc.outcome+"\n"), w.Body.String())
			if tc.outcome == "completed" {
				require.Equal(t, 4, usage.(*dto.Usage).CompletionTokens)
				require.Contains(t, w.Body.String(), "response.function_call_arguments.done")
			} else {
				require.NotContains(t, w.Body.String(), "response.completed")
				require.NotContains(t, w.Body.String(), "response.function_call_arguments.done")
			}
		})
	}
}
