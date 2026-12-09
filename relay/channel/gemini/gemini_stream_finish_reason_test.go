package gemini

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
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func geminiStreamChunksFromBody(t *testing.T, body string) []dto.ChatCompletionsStreamResponse {
	t.Helper()

	var chunks []dto.ChatCompletionsStreamResponse
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var chunk dto.ChatCompletionsStreamResponse
		require.NoError(t, common.UnmarshalJsonStr(data, &chunk))
		chunks = append(chunks, chunk)
	}
	return chunks
}

// A stream must carry finish_reason only once, in an empty-delta terminal
// chunk. Payload chunks (text, tool calls, or a frame that also carries a
// Gemini finish reason) must not carry it.
func TestGeminiChatStreamHandlerEmitsFinishReasonOnceInTerminalChunk(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 300
	t.Cleanup(func() {
		constant.StreamingTimeout = oldStreamingTimeout
	})

	for _, tc := range []struct {
		name       string
		frames     []string
		wantFinish string
	}{
		{
			name: "function call and STOP in the same frame",
			frames: []string{
				`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"get_weather","args":{"city":"Paris"}}}]},"finishReason":"STOP","index":0}]}`,
			},
			wantFinish: constant.FinishReasonToolCalls,
		},
		{
			name: "parallel tool calls across frames then STOP",
			frames: []string{
				`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"get_weather","args":{"city":"Paris"}}}]},"index":0}]}`,
				`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"get_time","args":{"zone":"UTC"}}}]},"index":0}]}`,
				`{"candidates":[{"content":{"parts":[]},"finishReason":"STOP","index":0}]}`,
			},
			wantFinish: constant.FinishReasonToolCalls,
		},
		{
			name: "MAX_TOKENS with content in the finish frame",
			frames: []string{
				`{"candidates":[{"content":{"parts":[{"text":"truncated"}]},"finishReason":"MAX_TOKENS","index":0}]}`,
			},
			wantFinish: constant.FinishReasonLength,
		},
		{
			name: "stream ends without an upstream finish",
			frames: []string{
				`{"candidates":[{"content":{"parts":[{"text":"hello"}]},"index":0}]}`,
			},
			wantFinish: constant.FinishReasonStop,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

			info := &relaycommon.RelayInfo{
				RelayFormat:     types.RelayFormatOpenAI,
				OriginModelName: "gemini-3.8-flash",
				ChannelMeta: &relaycommon.ChannelMeta{
					UpstreamModelName: "gemini-3.8-flash",
				},
			}

			var streamBody strings.Builder
			for _, frame := range tc.frames {
				streamBody.WriteString("data: " + frame + "\n")
			}
			streamBody.WriteString("data: [DONE]\n")
			resp := &http.Response{
				Body: io.NopCloser(strings.NewReader(streamBody.String())),
			}

			usage, newAPIError := GeminiChatStreamHandler(c, info, resp)
			require.Nil(t, newAPIError)
			require.NotNil(t, usage)

			chunks := geminiStreamChunksFromBody(t, recorder.Body.String())
			finishIndex := -1
			finishCount := 0
			for index, chunk := range chunks {
				for _, choice := range chunk.Choices {
					if choice.FinishReason == nil || *choice.FinishReason == "" {
						continue
					}
					finishCount++
					finishIndex = index
					require.Equal(t, tc.wantFinish, *choice.FinishReason)
					require.Empty(t, choice.Delta.GetContentString())
					require.Empty(t, choice.Delta.GetReasoningContent())
					require.Empty(t, choice.Delta.ToolCalls)
				}
			}
			require.Equal(t, 1, finishCount)
			require.GreaterOrEqual(t, finishIndex, 0)

			for _, chunk := range chunks[finishIndex+1:] {
				for _, choice := range chunk.Choices {
					require.Empty(t, choice.Delta.GetContentString())
					require.Empty(t, choice.Delta.GetReasoningContent())
					require.Empty(t, choice.Delta.ToolCalls)
				}
			}
		})
	}
}
