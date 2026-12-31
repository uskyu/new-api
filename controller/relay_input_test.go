package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestRelayInvalidClientInput(t *testing.T) {
	for _, tc := range []struct {
		path   string
		format types.RelayFormat
		body   string
	}{
		{"/v1/responses", types.RelayFormatOpenAIResponses, `{"model":"test"}`},
		{"/v1/chat/completions", types.RelayFormatOpenAI, `{"model":"test"}`},
		{"/v1/messages", types.RelayFormatClaude, `{"model":"test"}`},
		{"/v1/responses", types.RelayFormatOpenAIResponses, `{"model":"test","input":"x","stream":[]}`},
	} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		c.Request.Header.Set("Content-Type", "application/json")
		Relay(c, tc.format)
		common.CleanupBodyStorage(c)
		require.Equal(t, 400, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), `"error"`)
		if tc.format == types.RelayFormatClaude {
			require.Contains(t, rec.Body.String(), `"type":"error"`)
		} else {
			require.Contains(t, rec.Body.String(), `"invalid_request"`)
		}
		t.Logf("%s: %d", tc.path, rec.Code)
	}
}
