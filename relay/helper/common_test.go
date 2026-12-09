package helper

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestClaudeChunkDataDataFrameHasNoTrailingNewline(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

	event := `{"type":"content_block_delta","delta":{"text":"hi"}}`
	ClaudeChunkData(c, dto.ClaudeResponse{Type: "content_block_delta"}, event)

	require.Equal(t, "event: content_block_delta\ndata: "+event+"\n\n", recorder.Body.String())
}
