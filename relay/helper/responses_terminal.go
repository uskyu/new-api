package helper

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/gin-gonic/gin"
)

// ResponsesFailure is only for a still-writable stream. Never invent a
// completed response or replay an upstream error body on an interrupted stream.
func ResponsesFailure(c *gin.Context, responseID, code, message string) error {
	if c == nil || c.Writer == nil || requestContextDone(c) {
		return nil
	}
	event := dto.ResponsesStreamResponse{Type: "response.failed"}
	body, err := common.Marshal(gin.H{
		"type": event.Type,
		"response": gin.H{
			"id": responseID, "object": "response", "status": "failed",
			"error": gin.H{"type": "server_error", "code": code, "message": message},
		},
	})
	if err != nil {
		return err
	}
	return ResponseChunkData(c, event, string(body))
}
