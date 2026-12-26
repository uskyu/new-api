package dto

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
)

// TerminalStatus describes the protocol, independent of how the HTTP body
// ended. Some compatible providers put a failure inside response.completed.
func (e *ResponsesStreamResponse) TerminalStatus() string {
	switch e.Type {
	case "error", "response.error", "response.failed":
		return "failed"
	case "response.cancelled", "response.canceled":
		return "cancelled"
	}
	if e.Response != nil {
		switch strings.TrimSpace(common.JsonRawMessageToString(e.Response.Status)) {
		case "failed":
			return "failed"
		case "cancelled", "canceled":
			return "cancelled"
		case "incomplete":
			return "incomplete"
		case "", "completed":
			if e.Type == "response.completed" || e.Type == "response.done" {
				return "completed"
			}
		}
	}
	if e.Type == "response.incomplete" {
		return "incomplete"
	}
	return ""
}
