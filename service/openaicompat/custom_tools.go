package openaicompat

import (
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
)

func customToolFields(tool dto.ToolCallRequest) (dto.ToolCallRequest, error) {
	if len(tool.Custom) != 0 {
		// Nested Chat data takes precedence; a malformed nested tool must not
		// silently pick up a different name from its flat fallback.
		var nested dto.ToolCallRequest
		if err := common.Unmarshal(tool.Custom, &nested); err != nil {
			return nested, err
		}
		tool = nested
	}
	tool.Name = strings.TrimSpace(tool.Name)
	if tool.Name == "" {
		return tool, errors.New("custom tool requires a name")
	}
	return tool, nil
}

func responsesCustomTool(tool dto.ToolCallRequest) (map[string]any, error) {
	fields, err := customToolFields(tool)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"type": dto.CustomType, "name": fields.Name}
	if fields.Description != "" {
		out["description"] = fields.Description
	}
	if len(fields.Format) != 0 {
		out["format"] = fields.Format
	}
	return out, nil
}

func responsesHistoryCalls(msg *dto.Message, customIDs map[string]bool) ([]map[string]any, error) {
	if len(msg.ToolCalls) == 0 {
		return nil, nil
	}
	var calls []dto.ToolCallRequest
	if err := common.Unmarshal(msg.ToolCalls, &calls); err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(calls))
	for _, tc := range calls {
		id := strings.TrimSpace(tc.ID)
		if tc.Type == dto.CustomType {
			fields, err := customToolFields(tc)
			if err != nil {
				return nil, err
			}
			if id == "" || fields.Input == nil {
				return nil, errors.New("custom tool call requires id and input")
			}
			customIDs[id] = true
			items = append(items, map[string]any{"type": "custom_tool_call", "call_id": id, "name": fields.Name, "input": *fields.Input})
		} else if (tc.Type == "function" || tc.Type == "") && id != "" && strings.TrimSpace(tc.Function.Name) != "" {
			items = append(items, map[string]any{"type": "function_call", "call_id": tc.ID, "name": strings.TrimSpace(tc.Function.Name), "arguments": tc.Function.Arguments})
		}
	}
	return items, nil
}
