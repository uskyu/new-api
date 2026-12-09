package openai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOaiResponsesHandlerNormalizesTimestampAndReasoningUsage(t *testing.T) {
	oldMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(oldMode) })

	body := `{"id":"resp_1","object":"response","created_at":1741382417.0,"model":"gpt-test","output":[],"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":99,"reasoning_tokens":4}}`
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}

	usage, relayErr := OaiResponsesHandler(c, nil, resp)
	require.Nil(t, relayErr)
	require.Equal(t, 10, usage.PromptTokens)
	require.Equal(t, 5, usage.CompletionTokens)
	require.Equal(t, 99, usage.TotalTokens)
	require.Equal(t, 4, usage.CompletionTokenDetails.ReasoningTokens)

	responseBody := recorder.Body.String()
	require.Contains(t, responseBody, `"created_at":1741382417`)
	require.NotContains(t, responseBody, `"created_at":1741382417.0`)

	var forwarded dto.OpenAIResponsesResponse
	require.NoError(t, common.Unmarshal([]byte(responseBody), &forwarded))
	require.NotNil(t, forwarded.Usage)
	require.NotNil(t, forwarded.Usage.OutputTokensDetails)
	require.Equal(t, 4, forwarded.Usage.OutputTokensDetails.ReasoningTokens)
	require.Equal(t, 99, forwarded.Usage.TotalTokens)
	require.NotContains(t, responseBody, `"prompt_tokens"`)
	require.NotContains(t, responseBody, `"completion_tokens"`)
}

func TestOaiResponsesToChatStreamDoesNotDuplicateCompletedToolCall(t *testing.T) {
	oldMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(oldMode) })

	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	body := strings.Join([]string{
		`data: {"type":"response.created","response":{"id":"resp_1","object":"response","created_at":1741382417,"model":"gpt-test","output":[]}}`,
		``,
		`data: {"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","arguments":""}}`,
		``,
		`data: {"type":"response.function_call_arguments.delta","item_id":"fc_1","output_index":0,"delta":"{\"query\":"}`,
		``,
		`data: {"type":"response.function_call_arguments.delta","item_id":"fc_1","output_index":0,"delta":"\"status\"}"}`,
		``,
		`data: {"type":"response.function_call_arguments.done","item_id":"fc_1","output_index":0,"arguments":"{\"query\":\"status\"}"}`,
		``,
		`data: {"type":"response.completed","response":{"id":"resp_1","object":"response","created_at":1741382417,"model":"gpt-test","output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","arguments":"{\"query\":\"status\"}"}],"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}}}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-test"},
		IsStream:    true,
		RelayFormat: types.RelayFormatOpenAI,
	}

	usage, relayErr := OaiResponsesToChatStreamHandler(c, info, resp)
	require.Nil(t, relayErr)
	require.Equal(t, 15, usage.TotalTokens)

	var toolChunks []dto.ChatCompletionsStreamResponse
	for _, line := range strings.Split(recorder.Body.String(), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data: ") || line == "data: [DONE]" {
			continue
		}
		var chunk dto.ChatCompletionsStreamResponse
		require.NoError(t, common.UnmarshalJsonStr(strings.TrimPrefix(line, "data: "), &chunk))
		if len(chunk.Choices) > 0 && len(chunk.Choices[0].Delta.ToolCalls) > 0 {
			toolChunks = append(toolChunks, chunk)
		}
	}

	require.Len(t, toolChunks, 3)
	var arguments strings.Builder
	for _, chunk := range toolChunks {
		require.Len(t, chunk.Choices[0].Delta.ToolCalls, 1)
		toolCall := chunk.Choices[0].Delta.ToolCalls[0]
		require.NotNil(t, toolCall.Index)
		require.Equal(t, 0, *toolCall.Index)
		arguments.WriteString(toolCall.Function.Arguments)
	}
	require.Equal(t, `{"query":"status"}`, arguments.String())
	require.Equal(t, 1, strings.Count(recorder.Body.String(), `"name":"lookup"`))
	require.Equal(t, 1, strings.Count(recorder.Body.String(), "data: [DONE]"))
}

func TestOaiResponsesStreamHandlerNormalizesUsageAndSendsOneDone(t *testing.T) {
	oldMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(oldMode) })

	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	body := strings.Join([]string{
		`data: {"type":"response.created","response":{"id":"resp_1","object":"response","created_at":1741382417.0,"model":"gpt-test","output":[]}}`,
		``,
		`data: {"type":"response.completed","sequence_number":42,"response":{"id":"resp_1","object":"response","created_at":1741382417.25,"model":"gpt-test","output":[],"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":99,"output_tokens_details":{"reasoning_tokens":6}}}}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{},
		IsStream:    true,
	}

	usage, relayErr := OaiResponsesStreamHandler(c, info, resp)
	require.Nil(t, relayErr)
	require.Equal(t, 10, usage.PromptTokens)
	require.Equal(t, 5, usage.CompletionTokens)
	require.Equal(t, 99, usage.TotalTokens)
	require.Equal(t, 6, usage.CompletionTokenDetails.ReasoningTokens)

	responseBody := recorder.Body.String()
	require.Contains(t, responseBody, `"created_at":1741382417`)
	require.NotContains(t, responseBody, `"created_at":1741382417.0`)
	require.NotContains(t, responseBody, `"created_at":1741382417.25`)
	require.Contains(t, responseBody, `"output_tokens_details":{"reasoning_tokens":6}`)
	require.Contains(t, responseBody, `"sequence_number":42`)
	require.NotContains(t, responseBody, `"prompt_tokens"`)
	require.NotContains(t, responseBody, `"completion_tokens"`)
	require.Equal(t, 1, strings.Count(responseBody, "data: [DONE]"))
}

func TestOaiResponsesStreamHandlerEstimatesUsageForTruncatedStream(t *testing.T) {
	service.InitTokenEncoders()
	oldMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(oldMode) })

	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	const model = "gpt-test"
	toolOutput := "plan" + `{"cmd":"ls"}`
	tests := []struct {
		name           string
		body           string
		wantPrompt     int
		wantCompletion int
	}{
		{
			name: "tool call stream cut before terminal usage",
			body: strings.Join([]string{
				`data: {"type":"response.created","response":{"id":"resp_1","object":"response","created_at":1741382417,"model":"gpt-test","status":"in_progress","output":[]}}`,
				``,
				`data: {"type":"response.reasoning_summary_text.delta","item_id":"rs_1","output_index":0,"summary_index":0,"delta":"plan"}`,
				``,
				`data: {"type":"response.function_call_arguments.delta","item_id":"fc_1","output_index":1,"delta":"{\"cmd\":\"ls\"}"}`,
				``,
				`data: {"type":"response.output_item.done","output_index":1,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"shell","arguments":"{\"cmd\":\"ls\"}"}}`,
				``,
			}, "\n"),
			wantPrompt:     100,
			wantCompletion: service.CountTextToken(toolOutput, model),
		},
		{
			name: "created only then disconnect bills the prompt",
			body: strings.Join([]string{
				`data: {"type":"response.created","response":{"id":"resp_1","object":"response","created_at":1741382417,"model":"gpt-test","status":"in_progress","output":[]}}`,
				``,
			}, "\n"),
			wantPrompt: 100,
		},
		{
			name: "completed without usage estimates from terminal output",
			body: strings.Join([]string{
				`data: {"type":"response.completed","response":{"id":"resp_1","object":"response","created_at":1741382417,"model":"gpt-test","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"final answer"}]}]}}`,
				``,
			}, "\n"),
			wantPrompt:     100,
			wantCompletion: service.CountTextToken("final answer", model),
		},
		{
			name: "explicit failure without usage bills nothing",
			body: strings.Join([]string{
				`data: {"type":"response.created","response":{"id":"resp_1","object":"response","created_at":1741382417,"model":"gpt-test","status":"in_progress","output":[]}}`,
				``,
				`data: {"type":"response.failed","response":{"id":"resp_1","object":"response","created_at":1741382417,"model":"gpt-test","status":"failed","output":[]}}`,
				``,
			}, "\n"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			resp := &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(tt.body)),
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			}
			info := &relaycommon.RelayInfo{
				ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: model},
				IsStream:    true,
			}
			info.SetEstimatePromptTokens(100)

			usage, relayErr := OaiResponsesStreamHandler(c, info, resp)
			require.Nil(t, relayErr)
			require.Equal(t, tt.wantPrompt, usage.PromptTokens)
			require.Equal(t, tt.wantCompletion, usage.CompletionTokens)
			require.Equal(t, tt.wantPrompt+tt.wantCompletion, usage.TotalTokens)
		})
	}
}

func TestOaiResponsesStreamHandlerTimeoutSuppressesDone(t *testing.T) {
	oldMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(oldMode) })

	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 1
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	// Upstream never sends a terminal event: the stream must end via the
	// streaming timeout and must NOT look like a clean completion.
	pr, pw := io.Pipe()
	defer pw.Close()

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       pr,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{},
		IsStream:    true,
	}

	_, relayErr := OaiResponsesStreamHandler(c, info, resp)
	require.Nil(t, relayErr)
	require.NotContains(t, recorder.Body.String(), "[DONE]")
}

func TestOaiResponsesToChatStreamHandlerParallelToolCallsOnce(t *testing.T) {
	oldMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(oldMode) })

	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	body := strings.Join([]string{
		`data: {"type":"response.created","response":{"id":"resp_1","object":"response","created_at":1741382417,"model":"gpt-test","output":[]}}`,
		``,
		`data: {"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"fc_0","call_id":"call_0","name":"alpha","arguments":""}}`,
		``,
		`data: {"type":"response.output_item.added","output_index":1,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"beta","arguments":""}}`,
		``,
		`data: {"type":"response.function_call_arguments.delta","item_id":"fc_0","output_index":0,"delta":"{\"x\":1}"}`,
		``,
		`data: {"type":"response.function_call_arguments.delta","item_id":"fc_1","output_index":1,"delta":"{\"y\":2}"}`,
		``,
		`data: {"type":"response.completed","response":{"id":"resp_1","object":"response","created_at":1741382417,"model":"gpt-test","output":[{"type":"function_call","id":"fc_0","call_id":"call_0","name":"alpha","arguments":"{\"x\":1}"},{"type":"function_call","id":"fc_1","call_id":"call_1","name":"beta","arguments":"{\"y\":2}"}],"usage":{"input_tokens":3,"output_tokens":4,"total_tokens":7}}}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-test"},
		IsStream:    true,
		RelayFormat: types.RelayFormatOpenAI,
	}

	usage, relayErr := OaiResponsesToChatStreamHandler(c, info, resp)
	require.Nil(t, relayErr)
	require.Equal(t, 7, usage.TotalTokens)

	toolArgsByIndex := map[int]string{}
	var toolChunkCount int
	var finishReasons []string
	for _, line := range strings.Split(recorder.Body.String(), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data: ") || line == "data: [DONE]" {
			continue
		}
		var chunk dto.ChatCompletionsStreamResponse
		require.NoError(t, common.UnmarshalJsonStr(strings.TrimPrefix(line, "data: "), &chunk))
		for _, choice := range chunk.Choices {
			if choice.FinishReason != nil {
				finishReasons = append(finishReasons, *choice.FinishReason)
			}
			for _, tool := range choice.Delta.ToolCalls {
				toolChunkCount++
				require.NotNil(t, tool.Index)
				toolArgsByIndex[*tool.Index] += tool.Function.Arguments
			}
		}
	}
	require.Equal(t, map[int]string{0: `{"x":1}`, 1: `{"y":2}`}, toolArgsByIndex)
	require.Equal(t, 4, toolChunkCount)
	require.Equal(t, []string{"tool_calls"}, finishReasons)
	require.Equal(t, 1, strings.Count(recorder.Body.String(), `"name":"alpha"`))
	require.Equal(t, 1, strings.Count(recorder.Body.String(), `"name":"beta"`))
	require.Equal(t, 1, strings.Count(recorder.Body.String(), "data: [DONE]"))
}

func TestOaiResponsesToChatStreamHandlesResponseDoneTerminal(t *testing.T) {
	oldMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(oldMode) })

	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	// Codex-style terminal event is response.done (no upstream [DONE] sentinel).
	body := strings.Join([]string{
		`data: {"type":"response.created","response":{"id":"resp_1","object":"response","created_at":1741382417,"model":"gpt-test","output":[]}}`,
		``,
		`data: {"type":"response.output_text.delta","delta":"OK"}`,
		``,
		`data: {"type":"response.done","response":{"id":"resp_1","object":"response","created_at":1741382417,"model":"gpt-test","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"OK"}]}],"usage":{"input_tokens":12,"output_tokens":7,"total_tokens":19,"output_tokens_details":{"reasoning_tokens":4}}}}`,
		``,
	}, "\n")

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-test"},
		IsStream:    true,
		RelayFormat: types.RelayFormatOpenAI,
	}

	usage, relayErr := OaiResponsesToChatStreamHandler(c, info, resp)
	require.Nil(t, relayErr)
	require.Equal(t, 12, usage.PromptTokens)
	require.Equal(t, 7, usage.CompletionTokens)
	require.Equal(t, 19, usage.TotalTokens)
	require.Equal(t, 4, usage.CompletionTokenDetails.ReasoningTokens)

	responseBody := recorder.Body.String()
	require.Contains(t, responseBody, `"finish_reason":"stop"`)
	require.NotContains(t, responseBody, `"output_tokens_details"`)
	require.Equal(t, 1, strings.Count(responseBody, "data: [DONE]"))
}
