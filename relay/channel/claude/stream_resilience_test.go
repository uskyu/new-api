package claude

import (
	"context"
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
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestClaudeStreamHandlerDrainsFinalUsageAfterClientDisconnect(t *testing.T) {
	oldStreamingTimeout := constant.StreamingTimeout
	oldDrainTimeout := constant.ClaudeClientGoneDrainTimeout
	constant.StreamingTimeout = 30
	constant.ClaudeClientGoneDrainTimeout = 1
	t.Cleanup(func() {
		constant.StreamingTimeout = oldStreamingTimeout
		constant.ClaudeClientGoneDrainTimeout = oldDrainTimeout
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pr, pw := io.Pipe()
	t.Cleanup(func() {
		_ = pr.Close()
		_ = pw.Close()
	})

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil).WithContext(ctx)
	resp := &http.Response{Body: pr}
	info := &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatClaude,
		DisablePing: true,
		ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "claude-3-5-sonnet"},
	}

	type result struct {
		promptTokens     int
		completionTokens int
		err              *types.NewAPIError
	}
	resultChan := make(chan result, 1)
	go func() {
		usage, err := ClaudeStreamHandler(c, resp, info)
		streamResult := result{err: err}
		if usage != nil {
			streamResult.promptTokens = usage.PromptTokens
			streamResult.completionTokens = usage.CompletionTokens
		}
		resultChan <- streamResult
	}()

	_, err := fmt.Fprint(pw, "data: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"model\":\"claude-3-5-sonnet\",\"usage\":{\"input_tokens\":100,\"output_tokens\":1}}}\n")
	require.NoError(t, err)
	require.Eventually(t, func() bool { return recorder.Flushed }, time.Second, 10*time.Millisecond)

	cancel()
	_, err = fmt.Fprint(pw, "data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"input_tokens\":100,\"output_tokens\":25}}\n")
	require.NoError(t, err)
	_, err = fmt.Fprint(pw, "data: [DONE]\n")
	require.NoError(t, err)
	_ = pw.Close()

	select {
	case got := <-resultChan:
		require.Nil(t, got.err)
		require.Equal(t, 100, got.promptTokens)
		require.Equal(t, 25, got.completionTokens)
	case <-time.After(3 * time.Second):
		t.Fatal("Claude stream handler did not finish after draining final usage")
	}
	require.NotNil(t, info.StreamStatus)
	require.Equal(t, relaycommon.StreamEndReasonDone, info.StreamStatus.EndReason)
}

func newClaudeStreamTestInfo() *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatClaude,
		DisablePing: true,
		ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "claude-3-5-sonnet"},
	}
}

func newClaudeStreamTestContext(t *testing.T) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	return c, recorder
}

func TestClaudeStreamHandlerBillsPartialOutputAfterUpstreamError(t *testing.T) {
	c, recorder := newClaudeStreamTestContext(t)
	info := newClaudeStreamTestInfo()
	body := `data: {"type":"message_start","message":{"id":"msg_1","model":"claude-3-5-sonnet","usage":{"input_tokens":100,"output_tokens":1}}}
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"partial answer"}}
event: error
data: {"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}
`

	usage, streamErr := ClaudeStreamHandler(c, &http.Response{Body: io.NopCloser(strings.NewReader(body))}, info)

	require.Nil(t, streamErr, "an error after delivered output must not trigger a whole-request refund")
	require.NotNil(t, usage)
	require.Equal(t, 100, usage.PromptTokens)
	require.Greater(t, usage.CompletionTokens, 0)
	require.Equal(t, "anthropic", usage.UsageSemantic)
	require.Equal(t, 1, strings.Count(recorder.Body.String(), "event: message_start"), "a retried channel would add a second message_start")
	require.Contains(t, recorder.Body.String(), "event: error")
	require.Contains(t, recorder.Body.String(), "overloaded_error")
	require.NotNil(t, info.StreamStatus)
	require.True(t, info.StreamStatus.HasErrors())
}

func TestClaudeStreamHandlerUpstreamErrorBeforeOutputCanRetry(t *testing.T) {
	c, recorder := newClaudeStreamTestContext(t)
	info := newClaudeStreamTestInfo()
	body := `event: error
data: {"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}
`

	usage, streamErr := ClaudeStreamHandler(c, &http.Response{Body: io.NopCloser(strings.NewReader(body))}, info)

	require.Nil(t, usage)
	require.NotNil(t, streamErr)
	require.False(t, types.IsSkipRetryError(streamErr), "nothing reached the client, so another channel may retry")
	require.NotContains(t, recorder.Body.String(), "message_start")
}

func TestClaudeStreamHandlerStartedWithoutOutputDoesNotRetry(t *testing.T) {
	c, recorder := newClaudeStreamTestContext(t)
	info := newClaudeStreamTestInfo()
	body := `data: {"type":"message_start","message":{"id":"msg_1","model":"claude-3-5-sonnet","usage":{"input_tokens":100,"output_tokens":1}}}
event: error
data: {"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}
`

	usage, streamErr := ClaudeStreamHandler(c, &http.Response{Body: io.NopCloser(strings.NewReader(body))}, info)

	require.Nil(t, usage)
	require.NotNil(t, streamErr)
	require.True(t, types.IsSkipRetryError(streamErr), "message_start already reached the client, so a retry would duplicate it")
	require.Equal(t, 1, strings.Count(recorder.Body.String(), "event: message_start"))
}

func TestClaudeStreamHandlerDrainsFinalUsageForOpenAIFormatAfterDisconnect(t *testing.T) {
	info := &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatOpenAI,
		DisablePing: true,
		ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "claude-3-5-sonnet"},
	}
	claudeInfo := &ClaudeResponseInfo{Usage: &dto.Usage{}}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	_ = HandleStreamResponseData(c, info, claudeInfo, `{"type":"message_start","message":{"id":"msg_1","model":"claude-3-5-sonnet","usage":{"input_tokens":120,"output_tokens":2}}}`)
	_ = HandleStreamResponseData(c, info, claudeInfo, `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"input_tokens":120,"output_tokens":30}}`)

	require.True(t, claudeInfo.Done)
	require.Equal(t, 120, claudeInfo.Usage.PromptTokens)
	require.Equal(t, 30, claudeInfo.Usage.CompletionTokens)
}
