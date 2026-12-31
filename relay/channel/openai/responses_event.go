package openai

import (
	"errors"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/types"
	"github.com/tidwall/gjson"
)

// The scanner has already validated the JSON document. Native Responses can
// forward new tool shapes verbatim even if a field no longer matches our DTO.
// A converter, unlike a pass-through, must not fabricate a partly decoded tool.
func decodeResponsesEvent(data string, native bool) (*dto.ResponsesStreamResponse, error) {
	var event dto.ResponsesStreamResponse
	if err := common.UnmarshalJsonStr(data, &event); err != nil {
		if !native {
			return nil, errors.New("incompatible Responses conversion event")
		}
		// encoding/json may have partially populated the DTO. Only trust fields
		// decoded independently, including usage needed for settlement.
		event = dto.ResponsesStreamResponse{Type: gjson.Get(data, "type").Str}
		if raw := gjson.Get(data, "response"); raw.IsObject() {
			event.Response = &dto.OpenAIResponsesResponse{ID: raw.Get("id").Str, Status: []byte(raw.Get("status").Raw)}
			if created := raw.Get("created_at"); created.Type == gjson.Number {
				event.Response.CreatedAt = created.Float()
			}
			if usage := raw.Get("usage"); usage.IsObject() {
				var counters dto.Usage
				if err := common.UnmarshalJsonStr(usage.Raw, &counters); err != nil {
					return nil, errors.New("invalid Responses usage")
				}
				event.Response.Usage = &counters
			}
		}
	}
	for _, key := range []string{"error", "response.error"} {
		value := gjson.Get(data, key)
		if event.Type != "response.failed" && ((value.IsObject() && value.Raw != "{}") || strings.TrimSpace(value.Str) != "") {
			event.Type = "error"
			break
		}
	}
	if event.Type == "" || len(event.Type) > 160 || strings.IndexFunc(event.Type, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-')
	}) >= 0 {
		return nil, errors.New("invalid Responses event type")
	}
	if (event.Type == "response.completed" || event.Type == "response.done") && event.TerminalStatus() == "" {
		return nil, errors.New("invalid Responses completion envelope")
	}
	return &event, nil
}

// A JSON error in a successful upstream HTTP envelope is not a 200 completion.
func responsesJSONError(response *dto.OpenAIResponsesResponse) *types.NewAPIError {
	status := common.JsonRawMessageToString(response.Status)
	if upstream := response.GetOpenAIError(); upstream != nil && (upstream.Message != "" || upstream.Type != "" || upstream.Code != nil) {
		if upstream.Type == "" {
			upstream.Type = "server_error"
		}
		return types.WithOpenAIError(*upstream, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
	}
	if status == "failed" || status == "cancelled" || status == "canceled" {
		return types.NewOpenAIError(errors.New("upstream response "+status), types.ErrorCodeBadResponse, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
	}
	return nil
}

// Standard errors use top-level fields, legacy ones use error or response.error.
func responsesStreamError(data, outcome string) *types.NewAPIError {
	obj := gjson.Parse(data)
	for _, key := range []string{"response.error", "error"} {
		if nested := obj.Get(key); nested.IsObject() {
			obj = nested
			break
		}
	}
	code, message := obj.Get("code").Str, obj.Get("message").Str
	if message == "" {
		for _, key := range []string{"response.error", "error"} {
			if text := obj.Get(key).Str; text != "" {
				message = text
				break
			}
		}
	}
	if code == "" {
		code = "upstream_" + outcome
	}
	if message == "" {
		message = "Upstream response " + outcome
	}
	return types.WithOpenAIError(types.OpenAIError{
		Type: "server_error", Code: code, Message: common.MaskSensitiveInfo(message),
	}, http.StatusBadGateway)
}
