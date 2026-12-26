package openaicompat

import (
	"fmt"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResponsesResponseToChatPreservesTextAndToolCalls(t *testing.T) {
	resp := &dto.OpenAIResponsesResponse{
		ID:        "resp_1",
		CreatedAt: 123,
		Model:     "gpt-test",
		Output: []dto.ResponsesOutput{
			{
				Type: "message",
				Role: "assistant",
				Content: []dto.ResponsesOutputContent{
					{Type: "output_text", Text: "I will check that."},
				},
			},
			{
				Type:      "function_call",
				ID:        "fc_1",
				CallId:    "call_1",
				Name:      "lookup",
				Arguments: []byte(`{"query":"status"}`),
			},
		},
		Usage: &dto.Usage{
			InputTokens:  10,
			OutputTokens: 5,
		},
	}

	got, usage, err := ResponsesResponseToChatCompletionsResponse(resp, "chatcmpl-test")
	require.NoError(t, err)
	require.Equal(t, 10, usage.PromptTokens)
	require.Equal(t, 5, usage.CompletionTokens)
	require.Equal(t, 15, usage.TotalTokens)
	require.Len(t, got.Choices, 1)
	require.Equal(t, "tool_calls", got.Choices[0].FinishReason)
	require.Equal(t, "I will check that.", got.Choices[0].Message.StringContent())

	toolCalls := got.Choices[0].Message.ParseToolCalls()
	require.Len(t, toolCalls, 1)
	require.Equal(t, "call_1", toolCalls[0].ID)
	require.Equal(t, "lookup", toolCalls[0].Function.Name)
	require.Equal(t, `{"query":"status"}`, toolCalls[0].Function.Arguments)
}

func TestResponsesResponseToChatDoesNotRecoverCancelledTools(t *testing.T) {
	for _, status := range []string{`"failed"`, `"cancelled"`, `"canceled"`} {
		resp := &dto.OpenAIResponsesResponse{Status: []byte(status), Output: []dto.ResponsesOutput{{Type: "function_call", Name: "write_file", CallId: "call_stop"}}}
		got, _, err := ResponsesResponseToChatCompletionsResponse(resp, "chatcmpl-test")
		require.Error(t, err)
		require.Nil(t, got)
	}
}

func TestResponsesResponseToChatMapsIncompleteStatus(t *testing.T) {
	resp := &dto.OpenAIResponsesResponse{
		Status:            []byte(`"incomplete"`),
		IncompleteDetails: &dto.IncompleteDetails{Reason: "content_filter"},
		Output: []dto.ResponsesOutput{
			{
				Type: "message",
				Role: "assistant",
				Content: []dto.ResponsesOutputContent{
					{Type: "output_text", Text: "partial"},
				},
			},
		},
	}

	got, _, err := ResponsesResponseToChatCompletionsResponse(resp, "chatcmpl-test")
	require.NoError(t, err)
	require.Equal(t, "content_filter", got.Choices[0].FinishReason)
}

func TestResponsesResponseToChatPreservesReasoningText(t *testing.T) {
	resp := &dto.OpenAIResponsesResponse{
		Output: []dto.ResponsesOutput{
			{
				Type: "reasoning",
				Content: []dto.ResponsesOutputContent{
					{Text: "hidden reasoning"},
				},
			},
		},
	}

	got, _, err := ResponsesResponseToChatCompletionsResponse(resp, "chatcmpl-test")
	require.NoError(t, err)
	require.NotNil(t, got.Choices[0].Message.ReasoningContent)
	require.Equal(t, "hidden reasoning", *got.Choices[0].Message.ReasoningContent)
	require.Empty(t, got.Choices[0].Message.StringContent())
}

func TestBufferedTerminalPreservesAllMessages(t *testing.T) {
	state := newResponsesStreamTestState()
	resp := &dto.OpenAIResponsesResponse{Output: []dto.ResponsesOutput{
		{Type: "message", Content: []dto.ResponsesOutputContent{{Type: "output_text", Text: "first"}}},
		{Type: "message", Content: []dto.ResponsesOutputContent{{Type: "output_text", Text: " second"}}},
	}}
	chunks := mustResponsesStreamChunks(t, state, &dto.ResponsesStreamResponse{Type: "response.completed", Response: resp})
	var text string
	for _, chunk := range chunks {
		for _, choice := range chunk.Choices {
			text += choice.Delta.GetContentString()
		}
	}
	require.Equal(t, "first second", text)
	require.Equal(t, 1, countFinishReasons(chunks))
	require.Empty(t, FinalizeResponsesToChatStream(state))
}

func TestResponsesResponseCreatedAtAcceptsIntegerAndDecimal(t *testing.T) {
	tests := []struct {
		name        string
		createdAt   string
		wantCreated int64
	}{
		{name: "integer", createdAt: "1741382417", wantCreated: 1741382417},
		{name: "decimal", createdAt: "1741382417.75", wantCreated: 1741382417},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var resp dto.OpenAIResponsesResponse
			err := common.Unmarshal([]byte(`{"created_at":`+tt.createdAt+`,"model":"gpt-test"}`), &resp)
			require.NoError(t, err)

			got, _, err := ResponsesResponseToChatCompletionsResponse(&resp, "chatcmpl-test")
			require.NoError(t, err)
			require.Equal(t, tt.wantCreated, got.Created)
		})
	}
}

func TestUsageFromResponsesUsageReasoningPrecedenceAndTotal(t *testing.T) {
	usage := UsageFromResponsesUsage(&dto.Usage{
		InputTokens:     10,
		OutputTokens:    5,
		TotalTokens:     99,
		ReasoningTokens: 7,
		OutputTokensDetails: &dto.OutputTokenDetails{
			ReasoningTokens: 6,
		},
		CompletionTokenDetails: dto.OutputTokenDetails{
			ReasoningTokens: 5,
		},
	})

	require.Equal(t, 10, usage.PromptTokens)
	require.Equal(t, 5, usage.CompletionTokens)
	require.Equal(t, 99, usage.TotalTokens)
	require.Equal(t, 7, usage.CompletionTokenDetails.ReasoningTokens)

	usage = UsageFromResponsesUsage(&dto.Usage{
		OutputTokensDetails: &dto.OutputTokenDetails{ReasoningTokens: 6},
		CompletionTokenDetails: dto.OutputTokenDetails{
			ReasoningTokens: 5,
		},
	})
	require.Equal(t, 6, usage.CompletionTokenDetails.ReasoningTokens)

	usage = UsageFromResponsesUsage(&dto.Usage{
		CompletionTokenDetails: dto.OutputTokenDetails{ReasoningTokens: 5},
	})
	require.Equal(t, 5, usage.CompletionTokenDetails.ReasoningTokens)
}

func TestResponsesUsageOutputTokenDetailsMarshalRoundTrip(t *testing.T) {
	original := dto.Usage{
		InputTokens:     10,
		OutputTokens:    5,
		ReasoningTokens: 3,
	}
	original.NormalizeResponsesUsage()

	data, err := common.Marshal(original)
	require.NoError(t, err)

	var roundTrip dto.Usage
	require.NoError(t, common.Unmarshal(data, &roundTrip))
	require.NotNil(t, roundTrip.OutputTokensDetails)
	require.Equal(t, 3, roundTrip.OutputTokensDetails.ReasoningTokens)
	require.Equal(t, 3, roundTrip.ReasoningTokens)
}

func newResponsesStreamTestState() *ResponsesToChatStreamState {
	state := NewResponsesToChatStreamState("gpt-test", false)
	state.ID = "chatcmpl-test"
	state.Created = 123
	return state
}

func mustResponsesStreamChunks(t *testing.T, state *ResponsesToChatStreamState, event *dto.ResponsesStreamResponse) []dto.ChatCompletionsStreamResponse {
	t.Helper()
	chunks, err := ResponsesStreamEventToChatChunks(event, state)
	require.NoError(t, err)
	return chunks
}

func collectToolCallChunks(chunks []dto.ChatCompletionsStreamResponse) []dto.ToolCallResponse {
	var tools []dto.ToolCallResponse
	for _, chunk := range chunks {
		for _, choice := range chunk.Choices {
			tools = append(tools, choice.Delta.ToolCalls...)
		}
	}
	return tools
}

func countFinishReasons(chunks []dto.ChatCompletionsStreamResponse) int {
	count := 0
	for _, chunk := range chunks {
		for _, choice := range chunk.Choices {
			if choice.FinishReason != nil {
				count++
			}
		}
	}
	return count
}

func TestResponsesStreamEventToChatChunksDeduplicatesAddedDeltaCompletedToolCall(t *testing.T) {
	state := newResponsesStreamTestState()
	outputIndex := 0

	var chunks []dto.ChatCompletionsStreamResponse
	chunks = append(chunks, mustResponsesStreamChunks(t, state, &dto.ResponsesStreamResponse{
		Type:        responsesEventOutputItemAdded,
		OutputIndex: &outputIndex,
		Item: &dto.ResponsesOutput{
			Type:   responsesOutputTypeFunctionCall,
			ID:     "fc_1",
			CallId: "call_1",
			Name:   "lookup",
		},
	})...)
	chunks = append(chunks, mustResponsesStreamChunks(t, state, &dto.ResponsesStreamResponse{
		Type:        responsesEventFunctionArgsDelta,
		OutputIndex: &outputIndex,
		Delta:       `{"q":`,
	})...)
	chunks = append(chunks, mustResponsesStreamChunks(t, state, &dto.ResponsesStreamResponse{
		Type:        responsesEventFunctionArgsDelta,
		OutputIndex: &outputIndex,
		Delta:       `"x"}`,
	})...)
	chunks = append(chunks, mustResponsesStreamChunks(t, state, &dto.ResponsesStreamResponse{
		Type: responsesEventCompleted,
		Response: &dto.OpenAIResponsesResponse{
			Status: []byte(`"completed"`),
			Output: []dto.ResponsesOutput{
				{
					Type:      responsesOutputTypeFunctionCall,
					ID:        "fc_1",
					CallId:    "call_1",
					Name:      "lookup",
					Arguments: []byte(`{"q":"x"}`),
				},
			},
		},
	})...)

	tools := collectToolCallChunks(chunks)
	require.Len(t, tools, 3)
	toolIndexes := map[int]bool{}
	var arguments string
	for _, tool := range tools {
		require.NotNil(t, tool.Index)
		toolIndexes[*tool.Index] = true
		arguments += tool.Function.Arguments
	}
	assert.Equal(t, map[int]bool{0: true}, toolIndexes)
	assert.Equal(t, `{"q":"x"}`, arguments)
	assert.Equal(t, 1, countFinishReasons(chunks))
	require.NotNil(t, chunks[len(chunks)-1].Choices[0].FinishReason)
	assert.Equal(t, "tool_calls", *chunks[len(chunks)-1].Choices[0].FinishReason)
}

func TestResponsesStreamEventToChatChunksHandlesParallelToolCalls(t *testing.T) {
	state := newResponsesStreamTestState()

	var chunks []dto.ChatCompletionsStreamResponse
	for i, item := range []*dto.ResponsesOutput{
		{Type: responsesOutputTypeFunctionCall, ID: "fc_0", CallId: "call_0", Name: "first"},
		{Type: responsesOutputTypeFunctionCall, ID: "fc_1", CallId: "call_1", Name: "second"},
	} {
		outputIndex := i
		chunks = append(chunks, mustResponsesStreamChunks(t, state, &dto.ResponsesStreamResponse{
			Type:        responsesEventOutputItemAdded,
			OutputIndex: &outputIndex,
			Item:        item,
		})...)
		chunks = append(chunks, mustResponsesStreamChunks(t, state, &dto.ResponsesStreamResponse{
			Type:        responsesEventFunctionArgsDelta,
			OutputIndex: &outputIndex,
			Delta:       fmt.Sprintf(`{"index":%d}`, i),
		})...)
	}
	chunks = append(chunks, mustResponsesStreamChunks(t, state, &dto.ResponsesStreamResponse{
		Type: responsesEventCompleted,
		Response: &dto.OpenAIResponsesResponse{
			Status: []byte(`"completed"`),
			Output: []dto.ResponsesOutput{
				{Type: responsesOutputTypeFunctionCall, ID: "fc_0", CallId: "call_0", Name: "first", Arguments: []byte(`{"index":0}`)},
				{Type: responsesOutputTypeFunctionCall, ID: "fc_1", CallId: "call_1", Name: "second", Arguments: []byte(`{"index":1}`)},
			},
		},
	})...)

	tools := collectToolCallChunks(chunks)
	toolIndexes := map[int]string{}
	for _, tool := range tools {
		require.NotNil(t, tool.Index)
		toolIndexes[*tool.Index] += tool.Function.Arguments
	}
	assert.Equal(t, map[int]string{0: `{"index":0}`, 1: `{"index":1}`}, toolIndexes)
	assert.Equal(t, 1, countFinishReasons(chunks))
}

func TestResponsesStreamEventToChatChunksTerminalOutputOnlyOnce(t *testing.T) {
	state := newResponsesStreamTestState()
	terminal := &dto.ResponsesStreamResponse{
		Type: responsesEventCompleted,
		Response: &dto.OpenAIResponsesResponse{
			Status: []byte(`"completed"`),
			Output: []dto.ResponsesOutput{
				{
					Type: responsesOutputTypeMessage,
					Role: "assistant",
					Content: []dto.ResponsesOutputContent{
						{Type: "output_text", Text: "final answer"},
					},
				},
				{Type: responsesOutputTypeFunctionCall, ID: "fc_1", CallId: "call_1", Name: "lookup", Arguments: []byte(`{"q":"x"}`)},
			},
		},
	}

	chunks := mustResponsesStreamChunks(t, state, terminal)
	replayed := mustResponsesStreamChunks(t, state, terminal)
	require.Empty(t, replayed)

	var content string
	for _, chunk := range chunks {
		for _, choice := range chunk.Choices {
			content += choice.Delta.GetContentString()
		}
	}
	assert.Equal(t, "final answer", content)
	assert.Equal(t, 1, countFinishReasons(chunks))
	assert.Len(t, collectToolCallChunks(chunks), 1)
}

func TestResponsesStreamEventToChatChunksSupportsCustomToolAndReasoning(t *testing.T) {
	state := newResponsesStreamTestState()
	outputIndex := 0

	var chunks []dto.ChatCompletionsStreamResponse
	chunks = append(chunks, mustResponsesStreamChunks(t, state, &dto.ResponsesStreamResponse{
		Type:  responsesEventReasoningTextDelta,
		Delta: "thinking",
	})...)
	chunks = append(chunks, mustResponsesStreamChunks(t, state, &dto.ResponsesStreamResponse{
		Type:        responsesEventOutputItemAdded,
		OutputIndex: &outputIndex,
		Item: &dto.ResponsesOutput{
			Type:   responsesOutputTypeCustomToolCall,
			ID:     "ct_1",
			CallId: "call_custom",
			Name:   "apply_patch",
		},
	})...)
	chunks = append(chunks, mustResponsesStreamChunks(t, state, &dto.ResponsesStreamResponse{
		Type:        responsesEventCustomToolInputDelta,
		OutputIndex: &outputIndex,
		Delta:       "patch body",
	})...)
	chunks = append(chunks, mustResponsesStreamChunks(t, state, &dto.ResponsesStreamResponse{
		Type: responsesEventIncomplete,
		Response: &dto.OpenAIResponsesResponse{
			IncompleteDetails: &dto.IncompleteDetails{Reason: responsesIncompleteContentFilter},
		},
	})...)

	require.Len(t, chunks, 5)
	assert.Equal(t, "thinking", chunks[1].Choices[0].Delta.GetReasoningContent())
	assert.Equal(t, "apply_patch", chunks[2].Choices[0].Delta.ToolCalls[0].Function.Name)
	assert.Equal(t, "patch body", chunks[3].Choices[0].Delta.ToolCalls[0].Function.Arguments)
	require.NotNil(t, chunks[4].Choices[0].FinishReason)
	assert.Equal(t, "content_filter", *chunks[4].Choices[0].FinishReason)
}

func TestFinalizeResponsesToChatStreamIsIdempotent(t *testing.T) {
	state := newResponsesStreamTestState()
	outputIndex := 2
	chunks := mustResponsesStreamChunks(t, state, &dto.ResponsesStreamResponse{
		Type:        responsesEventFunctionArgsDelta,
		OutputIndex: &outputIndex,
		Delta:       `{"pending":true}`,
	})

	finalChunks := FinalizeResponsesToChatStream(state)
	require.Len(t, finalChunks, 3)
	tool := finalChunks[1].Choices[0].Delta.ToolCalls[0]
	assert.Equal(t, "call_output_2", tool.ID)
	assert.Equal(t, `{"pending":true}`, tool.Function.Arguments)
	require.NotNil(t, finalChunks[2].Choices[0].FinishReason)

	assert.Empty(t, chunks)
	assert.Empty(t, FinalizeResponsesToChatStream(state))
}
