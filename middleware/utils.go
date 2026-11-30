package middleware

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	pluginruntime "github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

// ValidRetryAfter reports whether value is a safe Retry-After header value:
// delta-seconds from 0 to 86400 or an HTTP-date. Empty values, values longer
// than 256 bytes and values containing CR/LF are refused so an upstream or
// plugin value can never become an invalid or injected response header.
func ValidRetryAfter(value string) bool {
	if value == "" || len(value) > 256 || strings.ContainsAny(value, "\r\n") {
		return false
	}
	// RFC 9110 allows either delta-seconds or an HTTP-date. Anything else must
	// fall back to the gateway's conservative default rather than become an
	// invalid response header.
	if seconds, err := strconv.ParseUint(value, 10, 32); err == nil {
		return seconds <= 86400
	}
	_, err := http.ParseTime(value)
	return err == nil
}

func abortWithOpenAiMessage(c *gin.Context, statusCode int, message string, code ...types.ErrorCode) {
	codeStr := ""
	if len(code) > 0 {
		codeStr = string(code[0])
	}
	userId := c.GetInt("id")
	_, preparedPluginRoute := c.Get(pluginruntime.ContextKeyRouteRequest)
	if !preparedPluginRoute || !RespondTaskPluginError(c, &dto.TaskError{
		Code:       codeStr,
		Message:    message,
		StatusCode: statusCode,
	}) {
		if statusCode == http.StatusTooManyRequests && c.Writer.Header().Get("Retry-After") == "" {
			// A plugin route resolves its own hint before rendering, preferring a
			// sanitized upstream value over this conservative whole-window default.
			c.Header("Retry-After", "60")
		}
		if statusCode == http.StatusBadRequest && IsHarnessVideoSubmission(c) {
			requestID := HarnessRequestID(c)
			harnessMessage := message
			if requestID != "" {
				harnessMessage = common.MessageWithRequestId(message, requestID)
			}
			if WriteHarnessVideoSubmissionError(c, statusCode, codeStr, harnessMessage) {
				logger.LogError(c.Request.Context(), common.LogText("user %d | %s", userId, message))
				return
			}
		}
		c.JSON(statusCode, gin.H{
			"error": gin.H{
				"message": common.MessageWithRequestId(message, c.GetString(common.RequestIdKey)),
				"type":    "new_api_error",
				"code":    codeStr,
			},
		})
	}
	c.Abort()
	logger.LogError(c.Request.Context(), common.LogText("user %d | %s", userId, message))
}

// invalidRequestStatus is the status of a request whose body could not be
// read or parsed: 413 when the body exceeds MAX_REQUEST_BODY_MB, else 400.
func invalidRequestStatus(err error) int {
	if common.IsRequestBodyTooLargeError(err) {
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusBadRequest
}

func abortWithMidjourneyMessage(c *gin.Context, statusCode int, code int, description string) {
	c.JSON(statusCode, gin.H{
		"description": description,
		"type":        "new_api_error",
		"code":        code,
	})
	c.Abort()
	logger.LogError(c.Request.Context(), description)
}
