package middleware

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// HarnessContractErrorBody is the error object used by the server-to-server
// Harness surfaces (B1-B4 and the /internal gateway namespace). The model-call
// surfaces deliberately keep their native OpenAI/Claude shape and expose the
// correlation through the X-NewAPI-Request-Id response header instead.
type HarnessContractErrorBody struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Retryable bool           `json:"retryable"`
	RequestId string         `json:"request_id"`
	Details   map[string]any `json:"details,omitempty"`
}

// HarnessRequestID returns the gateway request id for the current request and
// guarantees it is non-empty. The normal path is the globally mounted RequestId
// middleware; the fallback keeps direct handler tests and any future route that
// forgets the middleware from emitting an uncorrelatable error.
func HarnessRequestID(c *gin.Context) string {
	if c == nil {
		return ""
	}
	id := c.GetString(common.RequestIdKey)
	if id == "" && c.Request != nil {
		if value, ok := c.Request.Context().Value(common.RequestIdKey).(string); ok {
			id = value
		}
	}
	if id == "" {
		id = common.NewRequestId()
	}
	c.Header(common.RequestIdKey, id)
	c.Header(NewAPIRequestIdHeader, id)
	return id
}

// WriteHarnessContractError renders the contract envelope and aborts the
// handler chain. It is intentionally separate from abortWithOpenAiMessage so
// ordinary sk- clients and native model errors never grow Harness-only fields.
func WriteHarnessContractError(c *gin.Context, status int, code, message string, retryable bool, details map[string]any) {
	if c == nil {
		return
	}
	requestID := HarnessRequestID(c)
	c.JSON(status, gin.H{"error": HarnessContractErrorBody{
		Code:      code,
		Message:   message,
		Retryable: retryable,
		RequestId: requestID,
		Details:   details,
	}})
	c.Abort()
}

// IsHarnessInternalPath reports whether the request is on the server-to-server
// /internal/v1/gateway namespace. Those routes must answer with the contract
// envelope even when authentication fails before a controller runs.
func IsHarnessInternalPath(c *gin.Context) bool {
	if c == nil || c.Request == nil || c.Request.URL == nil {
		return false
	}
	return strings.HasPrefix(c.Request.URL.Path, "/internal/v1/gateway")
}

// HarnessRetryable is the contract default for an internal read/health error.
// A routing miss is permanent for the caller; a 5xx gateway failure is retryable.
func HarnessRetryable(status int) bool {
	return status >= http.StatusInternalServerError
}

// HarnessVideoSubmissionErrorBody is the native OpenAI error envelope with the
// stable task/video code and correlation fields. Type and message stay in their
// original positions so existing clients can keep reading them; the extra
// fields are only emitted for a verified Harness video submission.
type HarnessVideoSubmissionErrorBody struct {
	Message   string `json:"message"`
	Type      string `json:"type"`
	Code      string `json:"code"`
	RequestId string `json:"request_id"`
	Retryable bool   `json:"retryable"`
}

// IsHarnessVideoSubmission reports whether the current request is a verified
// Harness task/video submission. Retrieval routes are GET and are deliberately
// excluded, so their existing envelopes do not change.
func IsHarnessVideoSubmission(c *gin.Context) bool {
	if c == nil || c.Request == nil || c.Request.URL == nil || c.Request.Method != http.MethodPost {
		return false
	}
	if common.GetContextKeyString(c, constant.ContextKeyHarnessSubject) == "" {
		return false
	}
	path := strings.TrimSuffix(c.Request.URL.Path, "/")
	return path == "/v1/videos" || strings.HasPrefix(path, "/v1/videos/") || path == "/v1/video/generations"
}

// WriteHarnessVideoSubmissionError renders a local video-submission rejection
// for a verified Harness caller. It returns false for every other caller and
// status so the legacy envelope is left untouched.
func WriteHarnessVideoSubmissionError(c *gin.Context, status int, code, message string) bool {
	if c == nil || (status != http.StatusBadRequest && (status < http.StatusInternalServerError || status > 599)) || !IsHarnessVideoSubmission(c) {
		return false
	}
	requestID := HarnessRequestID(c)
	code = harnessVideoSubmissionErrorCode(status, code, message)
	c.JSON(status, gin.H{"error": HarnessVideoSubmissionErrorBody{
		Message:   message,
		Type:      "new_api_error",
		Code:      code,
		RequestId: requestID,
		Retryable: false,
	}})
	c.Abort()
	return true
}

// harnessVideoSubmissionErrorCode gives a local 400 a stable task/video code.
// A code already meaningful to another contract (for example the correlation
// middleware's REQUEST_INVALID) and a stable task code pass through unchanged;
// generic placeholders are normalized from the message.
func harnessVideoSubmissionErrorCode(status int, fallbackCode, message string) string {
	code := strings.TrimSpace(fallbackCode)
	if status >= http.StatusInternalServerError && status <= 599 {
		switch code {
		case "", "task_protocol_error":
			if status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout {
				return "upstream_unavailable"
			}
			return "internal_error"
		default:
			return code
		}
	}
	if status != http.StatusBadRequest {
		return code
	}
	if code == service.HarnessErrCodeRequestInvalid {
		return code
	}
	taskErr := &taskdto.TaskError{Code: code, Message: message, StatusCode: status}
	service.NormalizeTaskErrorContract(taskErr)
	if service.IsStableTaskErrorCode(taskErr.Code) {
		return taskErr.Code
	}
	switch code {
	case "", "invalid_request", "invalid_request_error", "task_protocol_error",
		"plugin_request_invalid", "missing_model", "invalid_api_platform":
		return string(types.ErrorCodeRequestInvalid)
	default:
		return code
	}
}
