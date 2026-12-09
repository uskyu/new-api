package openai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAIResponsesCompactionRequestPromptCacheFieldsRoundTrip(t *testing.T) {
	t.Run("present", func(t *testing.T) {
		body := `{"model":"gpt-test","prompt_cache_options":{"mode":"explicit"},"prompt_cache_retention":"24h"}`
		var req dto.OpenAIResponsesCompactionRequest
		require.NoError(t, common.UnmarshalJsonStr(body, &req))
		require.JSONEq(t, `{"mode":"explicit"}`, string(req.PromptCacheOptions))
		require.JSONEq(t, `"24h"`, string(req.PromptCacheRetention))

		encoded, err := common.Marshal(req)
		require.NoError(t, err)
		var decoded map[string]any
		require.NoError(t, common.Unmarshal(encoded, &decoded))
		require.Equal(t, map[string]any{"mode": "explicit"}, decoded["prompt_cache_options"])
		require.Equal(t, "24h", decoded["prompt_cache_retention"])
	})

	t.Run("explicit empty retention", func(t *testing.T) {
		var req dto.OpenAIResponsesCompactionRequest
		require.NoError(t, common.UnmarshalJsonStr(`{"model":"gpt-test","prompt_cache_retention":""}`, &req))

		encoded, err := common.Marshal(req)
		require.NoError(t, err)
		var decoded map[string]any
		require.NoError(t, common.Unmarshal(encoded, &decoded))
		retention, exists := decoded["prompt_cache_retention"]
		require.True(t, exists)
		require.Equal(t, "", retention)
	})

	t.Run("absent", func(t *testing.T) {
		var req dto.OpenAIResponsesCompactionRequest
		require.NoError(t, common.UnmarshalJsonStr(`{"model":"gpt-test"}`, &req))

		encoded, err := common.Marshal(req)
		require.NoError(t, err)
		require.NotContains(t, string(encoded), "prompt_cache_options")
		require.NotContains(t, string(encoded), "prompt_cache_retention")
	})
}

func TestOaiResponsesCompactionHandlerBillsCacheWriteTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name            string
		inputDetails    string
		wantCached      int
		wantCacheCreate int
	}{
		{
			name:            "native cache write tokens",
			inputDetails:    `"cached_tokens":10,"cache_write_tokens":40`,
			wantCached:      10,
			wantCacheCreate: 40,
		},
		{
			name:            "cache write wins over cached creation",
			inputDetails:    `"cached_creation_tokens":25,"cache_write_tokens":40`,
			wantCacheCreate: 40,
		},
		{
			name:            "cached creation only",
			inputDetails:    `"cached_creation_tokens":25`,
			wantCacheCreate: 25,
		},
		{
			name:         "zero cache write",
			inputDetails: `"cached_tokens":10,"cache_write_tokens":0`,
			wantCached:   10,
		},
		{
			name:         "absent",
			inputDetails: `"cached_tokens":10`,
			wantCached:   10,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := `{"id":"cmp_1","object":"response.compaction","created_at":1,"output":[],"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105,"input_tokens_details":{` + tt.inputDetails + `}}}`
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses/compact", nil)
			resp := &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     http.Header{"Content-Type": []string{"application/json"}},
			}

			usage, relayErr := OaiResponsesCompactionHandler(c, resp)
			require.Nil(t, relayErr)
			require.Equal(t, 100, usage.PromptTokens)
			require.Equal(t, 5, usage.CompletionTokens)
			require.Equal(t, 105, usage.TotalTokens)
			require.Equal(t, tt.wantCached, usage.PromptTokensDetails.CachedTokens)
			require.Equal(t, tt.wantCacheCreate, usage.PromptTokensDetails.CachedCreationTokens)
			require.Contains(t, recorder.Body.String(), body)
		})
	}
}
