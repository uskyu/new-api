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
	"github.com/tidwall/gjson"
)

func TestNativeGeminiResponses(t *testing.T) {
	previous := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previous })
	for _, stream := range []bool{false, true} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
		info := &relaycommon.RelayInfo{RelayFormat: types.RelayFormatOpenAIResponses, IsStream: stream, DisablePing: true, ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-2.5-flash"}}
		req := dto.OpenAIResponsesRequest{Model: info.UpstreamModelName, Input: []byte(`[{"role":"user","content":[{"type":"input_audio","audio_url":"data:audio/mpeg;base64,YWJj"}]}]`)}
		converted, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, req)
		require.NoError(t, err)
		raw, err := common.Marshal(converted)
		require.NoError(t, err)
		require.Contains(t, string(raw), "audio/mpeg")
		require.NotContains(t, string(raw), "audio/audio/")
		body := `{"candidates":[{"content":{"parts":[{"text":"heard"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":9,"candidatesTokenCount":2,"totalTokenCount":11}}`
		if stream {
			body = "data: " + body + "\n\n"
		}
		usage, apiErr := (&Adaptor{}).DoResponse(c, &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, info)
		require.Nil(t, apiErr)
		require.Equal(t, 11, usage.(*dto.Usage).TotalTokens)
		if stream {
			require.Contains(t, w.Body.String(), "response.completed")
		} else {
			require.Equal(t, "heard", gjson.Get(w.Body.String(), "output.0.content.0.text").Str)
		}
	}
}
