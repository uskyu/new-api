package openai

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func responsesStreamFixture(t *testing.T, data string) (*gin.Context, *http.Response, *relaycommon.RelayInfo, *httptest.ResponseRecorder) {
	t.Helper()
	previous := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previous })
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	info := &relaycommon.RelayInfo{IsStream: true, RelayFormat: types.RelayFormatOpenAIResponses,
		ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-test"}}
	info.SetEstimatePromptTokens(41)
	return c, &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, info, recorder
}

func TestResponsesTerminalIntegrity(t *testing.T) {
	service.InitTokenEncoders()
	const start = `data: {"type":"response.created","response":{"id":"resp_test","status":"in_progress"}}` + "\n\n"
	for _, tc := range []struct {
		name, last, want, marker string
	}{
		{"clean EOF", "", "terminal_missing", "terminal_missing"},
		{"bare done", "[DONE]", "terminal_missing", "terminal_missing"},
		{"sentinel only", "data: [DONE]", "terminal_missing", "terminal_missing"},
		{"bad completion", `data: {"type":"response.completed"}`, "terminal_missing", "terminal_missing"},
		{"invalid json", `data: {"type":`, "terminal_missing", "terminal_missing"},
		{"upstream error", `data: {"type":"error","message":"busy","code":"rate_limited"}`, "failed", "rate_limited"},
		{"status failure", `data: {"type":"response.completed","response":{"status":"failed","error":{"message":"busy"}}}`, "failed", "busy"},
		{"string error", `data: {"error":"backend unavailable"}`, "failed", "backend unavailable"},
		{"hybrid error", `data: {"type":"response.completed","response":{"status":"completed"},"error":{"message":"not completed"}}`, "failed", "not completed"},
		{"native failure", `data: {"type":"response.failed","response":{"status":"failed"}}`, "failed", "response.failed"},
		{"incomplete", `data: {"type":"response.incomplete","response":{"status":"incomplete"}}`, "incomplete", "response.incomplete"},
		{"cancelled", `data: {"type":"response.cancelled","response":{"status":"cancelled"}}`, "cancelled", "response.cancelled"},
		{"completed", `data: {"type":"response.completed","response":{"status":"completed"}}`, "completed", "response.completed"},
		{"done alias", `data: {"type":"response.done","response":{"status":"completed"}}`, "completed", "response.completed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, resp, info, w := responsesStreamFixture(t, start+tc.last+"\n\n")
			usage, apiErr := OaiResponsesStreamHandler(c, info, resp)
			require.Nil(t, apiErr)
			require.Equal(t, tc.want, info.StreamStatus.Responses.Outcome)
			require.Equal(t, tc.want == "completed", info.StreamStatus.IsNormalEnd())
			require.Contains(t, w.Body.String(), tc.marker)
			require.Equal(t, tc.want == "completed", strings.Contains(w.Body.String(), "data: [DONE]"))
			if tc.want == "failed" || tc.want == "terminal_missing" {
				require.Equal(t, 1, strings.Count(w.Body.String(), "event: response.failed\n"))
				require.NotContains(t, w.Body.String(), "event: response.completed")
			}
			if tc.want == "failed" || tc.want == "cancelled" {
				require.Zero(t, usage.PromptTokens)
			}
			require.True(t, info.StreamStatus.DownstreamStarted)
			t.Logf("%s: %s", tc.name, info.StreamStatus.Summary())
		})
	}
}

func TestResponsesOpaqueToolAndMultiline(t *testing.T) {
	body := ": keepalive\r\n\r\nevent: response.output_item.added\r\ndata: {\"item\": {\"type\":\"new_tool\",\r\ndata: \"content\":{\"custom\":true}}}\r\n\r\n" +
		`data: {"type":"response.in_progress","response":{"usage":{"input_tokens":20,"output_tokens":6,"total_tokens":26}}}` + "\n" +
		`data: {"type":"response.completed","response":{"status":"completed","output":[]}}` + "\n\n"
	c, resp, info, w := responsesStreamFixture(t, body)
	usage, apiErr := OaiResponsesStreamHandler(c, info, resp)
	require.Nil(t, apiErr)
	require.Equal(t, 26, usage.TotalTokens)
	require.Equal(t, 3, info.ReceivedResponseCount)
	require.Contains(t, w.Body.String(), "event: response.output_item.added\n")
	require.Contains(t, w.Body.String(), `"custom":true`)
	require.Equal(t, 1, strings.Count(w.Body.String(), "data: [DONE]"))
	require.NotContains(t, w.Body.String(), ": keepalive")
	require.Equal(t, "response.completed", info.StreamStatus.Responses.LastEvent)
}

func TestResponsesToChatPartialToolIsNotCompleted(t *testing.T) {
	service.InitTokenEncoders()
	const prefix = `data: {"type":"response.created","response":{"id":"resp_1"}}

data: {"type":"response.output_item.added","item":{"id":"item_1","type":"function_call","call_id":"call_1","name":"build_ppt"},"output_index":0}

data: {"type":"response.function_call_arguments.delta","output_index":0,"item_id":"item_1","delta":"{\"name\":"}

`
	for _, last := range []string{"", `data: {"type":"response.cancelled"}`, `data: {"type":"error","message":"interrupted"}`, "data: [DONE]"} {
		c, resp, info, w := responsesStreamFixture(t, prefix+last+"\n\n")
		info.RelayFormat = types.RelayFormatOpenAI
		usage, apiErr := OaiResponsesToChatStreamHandler(c, info, resp)
		if apiErr != nil {
			require.True(t, types.IsSkipRetryError(apiErr))
		} else {
			require.NotNil(t, usage)
			require.Contains(t, w.Body.String(), `"error"`)
		}
		require.NotContains(t, w.Body.String(), `"finish_reason":"tool_calls"`)
		require.NotContains(t, w.Body.String(), `"finish_reason":"stop"`)
		require.False(t, info.StreamStatus.IsNormalEnd())
	}
}

func TestResponsesIdleKeepaliveOverHTTP(t *testing.T) {
	previous, timeout := constant.ResponsesIdlePingSeconds, constant.StreamingTimeout
	constant.ResponsesIdlePingSeconds, constant.StreamingTimeout = 1, 4
	t.Cleanup(func() { constant.ResponsesIdlePingSeconds, constant.StreamingTimeout = previous, timeout })
	pr, pw := io.Pipe()
	defer pr.Close()
	result := make(chan *relaycommon.RelayInfo, 1)
	router := gin.New()
	router.POST("/v1/responses", func(c *gin.Context) {
		info := &relaycommon.RelayInfo{IsStream: true, RelayFormat: types.RelayFormatOpenAIResponses, ChannelMeta: &relaycommon.ChannelMeta{}}
		_, _ = OaiResponsesStreamHandler(c, info, &http.Response{StatusCode: 200, Body: pr})
		result <- info
	})
	server := httptest.NewServer(router)
	defer server.Close()
	defer pw.Close()
	go func() { _, _ = fmt.Fprint(pw, ": upstream\n\n") }()
	client := &http.Client{Timeout: 5 * time.Second}
	r, err := client.Post(server.URL+"/v1/responses", "application/json", strings.NewReader("{}"))
	require.NoError(t, err)
	defer r.Body.Close()
	reader := bufio.NewReader(r.Body)
	line, err := reader.ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, ": PING\n", line)
	_, err = fmt.Fprint(pw, "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"r\",\"status\":\"completed\"}}\n\n")
	require.NoError(t, err)
	body, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Contains(t, string(body), "event: response.completed")
	require.Equal(t, 1, strings.Count(string(body), "[DONE]"))
	info := <-result
	require.Equal(t, 1, info.ReceivedResponseCount)
	require.Equal(t, 1, info.StreamStatus.Responses.Heartbeats)
	t.Logf("HTTP %d: %s", r.StatusCode, info.StreamStatus.Summary())
}

func TestResponsesErrorAfterCommittedPing(t *testing.T) {
	c, _, info, w := responsesStreamFixture(t, "")
	helper.SetEventStreamHeaders(c)
	require.NoError(t, helper.PingData(c))
	helper.StreamErrorData(c, info.RelayFormat, types.NewOpenAIError(fmt.Errorf("failed"), types.ErrorCodeBadResponse, 502), info)
	require.Contains(t, w.Body.String(), "event: response.failed")
	require.NotContains(t, w.Body.String(), "[DONE]")
}

func TestClaudeMessageStartOnceOnBufferedChunk(t *testing.T) {
	for _, first := range []bool{false, true} {
		c, _, info, w := responsesStreamFixture(t, "")
		info.RelayFormat = types.RelayFormatClaude
		if first {
			require.NoError(t, HandleStreamFormat(c, info, `{"id":"a","choices":[{"delta":{"role":"assistant"}}]}`, false, false))
		}
		HandleFinalResponse(c, info, `{"id":"a","choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`, "a", 0, "gpt-test", "", &dto.Usage{PromptTokens: 4, CompletionTokens: 1}, true)
		require.Equal(t, 1, strings.Count(w.Body.String(), "event: message_start\n"))
		require.Equal(t, 1, strings.Count(w.Body.String(), "event: message_stop\n"))
	}
}
