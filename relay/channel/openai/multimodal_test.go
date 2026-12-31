package openai

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/require"
)

func TestResponsesErrorEnvelopeInSuccessStatus(t *testing.T) {
	for _, body := range []string{`{"status":"failed"}`, `{"error":"busy"}`, `{"status":"completed","error":{"message":"bad"}}`} {
		for _, handler := range []bool{false, true} {
			c, resp, info, w := responsesStreamFixture(t, body)
			info.IsStream = false
			var apiErr *types.NewAPIError
			if handler {
				_, apiErr = OaiResponsesToChatHandler(c, info, resp)
			} else {
				_, apiErr = OaiResponsesHandler(c, info, resp)
			}
			require.NotNil(t, apiErr)
			require.Equal(t, 502, apiErr.StatusCode)
			require.True(t, types.IsSkipRetryError(apiErr))
			require.Empty(t, w.Body.String())
		}
	}
}

func TestChatStreamAudioAndToolDelta(t *testing.T) {
	c, _, info, w := responsesStreamFixture(t, "")
	info.RelayFormat = types.RelayFormatOpenAI
	require.NoError(t, HandleStreamFormat(c, info, `{"choices":[{"delta":{"audio":{"data":"YWJj"},"tool_calls":[{"index":0,"function":{"arguments":"{}"}}]}}]}`, true, false))
	require.Contains(t, w.Body.String(), `"audio":{"data":"YWJj"}`)
	require.NotContains(t, w.Body.String(), `"type":null`)
}

func TestChatToClaudeTruncatedTool(t *testing.T) {
	c, _, info, w := responsesStreamFixture(t, "")
	info.RelayFormat = types.RelayFormatClaude
	require.NoError(t, HandleStreamFormat(c, info, `{"id":"a","choices":[{"delta":{"tool_calls":[{"index":5,"id":"x","function":{"name":"lookup","arguments":"{"}}]}}]}`, false, false))
	HandleFinalResponse(c, info, `{"id":"a","choices":[{"delta":{},"finish_reason":"tool_calls"}]}`, "a", 0, "gpt-test", "", &dto.Usage{}, false)
	require.Equal(t, 1, strings.Count(w.Body.String(), "event: error\n"))
	require.NotContains(t, w.Body.String(), "event: message_stop")
}
