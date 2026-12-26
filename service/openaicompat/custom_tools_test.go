package openaicompat

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/stretchr/testify/require"
)

func TestChatCustomToolsAndHistory(t *testing.T) {
	for _, tool := range []string{
		`{"type":"custom","name":"edit","description":"Edit","format":{"type":"text"}}`,
		`{"type":"custom","name":"ignore","custom":{"name":"edit","description":"Edit","format":{"type":"text"}}}`,
	} {
		var req dto.GeneralOpenAIRequest
		require.NoError(t, common.UnmarshalJsonStr(`{"model":"gpt-test","tools":[`+tool+`],"tool_choice":{"type":"custom","custom":{"name":"edit"}},"messages":[
		 {"role":"assistant","tool_calls":[{"id":"c","type":"custom","custom":{"name":"edit","input":""}}]},
		 {"role":"tool","tool_call_id":"c","content":"saved"},
		 {"role":"assistant","content":"","tool_calls":[{"id":"f","type":"function","function":{"name":"read","arguments":"{}"}}]},
		 {"role":"tool","tool_call_id":"f","content":"ok"}
		]}`, &req))
		resp, err := ChatCompletionsRequestToResponsesRequest(&req)
		require.NoError(t, err)
		require.JSONEq(t, `[{"type":"custom","name":"edit","description":"Edit","format":{"type":"text"}}]`, string(resp.Tools))
		require.JSONEq(t, `{"type":"custom","name":"edit"}`, string(resp.ToolChoice))
		require.JSONEq(t, `[{"role":"assistant","content":""},{"type":"custom_tool_call","name":"edit","call_id":"c","input":""},{"type":"custom_tool_call_output","call_id":"c","output":"saved"},{"role":"assistant","content":""},{"type":"function_call","name":"read","call_id":"f","arguments":"{}"},{"type":"function_call_output","call_id":"f","output":"ok"}]`, string(resp.Input))
	}
	for _, raw := range []string{`{"tools":[{"type":"custom","name":" "}]}`, `{"tool_choice":{"type":"custom","name":42}}`, `{"tools":[{"type":"custom","name":"flat","custom":{}}]}`} {
		var req dto.GeneralOpenAIRequest
		require.NoError(t, common.UnmarshalJsonStr(raw, &req))
		req.Model = "gpt-test"
		_, err := ChatCompletionsRequestToResponsesRequest(&req)
		require.Error(t, err)
	}
}

func TestBufferedCustomToolInput(t *testing.T) {
	var response dto.OpenAIResponsesResponse
	require.NoError(t, common.UnmarshalJsonStr(`{"status":"completed","output":[{"type":"custom_tool_call","name":"edit","call_id":"c","input":"literal patch"}]}`, &response))
	chunks := mustResponsesStreamChunks(t, newResponsesStreamTestState(), &dto.ResponsesStreamResponse{Type: "response.completed", Response: &response})
	tools := collectToolCallChunks(chunks)
	require.Len(t, tools, 1)
	require.Equal(t, "literal patch", tools[0].Function.Arguments)
}
