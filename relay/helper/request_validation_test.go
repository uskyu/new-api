package helper

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestRequestValidationStatus(t *testing.T) {
	for path, format := range map[string]types.RelayFormat{"/v1/responses": types.RelayFormatOpenAIResponses, "/v1/chat/completions": types.RelayFormatOpenAI, "/v1/messages": types.RelayFormatClaude} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", path, strings.NewReader(`{"model":"test"}`))
		c.Request.Header.Set("Content-Type", "application/json")
		_, err := GetAndValidateRequest(c, format)
		common.CleanupBodyStorage(c)
		require.Error(t, err)
		apiErr := RequestValidationError(err)
		require.Equal(t, 400, apiErr.StatusCode)
		require.True(t, types.IsSkipRetryError(apiErr))
		t.Logf("%s => %d %s", path, apiErr.StatusCode, apiErr.GetErrorCode())
	}
	require.Equal(t, 413, RequestValidationError(common.ErrRequestBodyTooLarge).StatusCode)
	require.Equal(t, 500, RequestValidationError(&os.PathError{Op: "read", Err: os.ErrPermission}).StatusCode)
}
