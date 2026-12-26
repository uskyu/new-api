package claude

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/stretchr/testify/require"
)

func TestClaudeChatMultipleContentBlocks(t *testing.T) {
	resp := ResponseClaude2OpenAI(&dto.ClaudeResponse{Content: []dto.ClaudeMediaMessage{
		{Type: "thinking", Thinking: common.GetPointer("part 1")},
		{Type: "text", Text: common.GetPointer("answer")},
		{Type: "thinking", Thinking: common.GetPointer(" + 2")},
		{Type: "text", Text: common.GetPointer(" here")},
	}})
	require.Equal(t, "answer here", resp.Choices[0].Message.StringContent())
	require.Equal(t, "part 1 + 2", resp.Choices[0].Message.GetReasoningContent())
	s := &claudeChatStream{}
	chunk, err := s.convert(&dto.ClaudeResponse{Type: "content_block_start", ContentBlock: &dto.ClaudeMediaMessage{Type: "thinking", Thinking: common.GetPointer("plan")}})
	require.NoError(t, err)
	require.Equal(t, "plan", chunk.Choices[0].Delta.GetReasoningContent())
	chunk, err = s.convert(&dto.ClaudeResponse{Type: "content_block_delta", Delta: &dto.ClaudeMediaMessage{Type: "signature_delta"}})
	require.NoError(t, err)
	require.Nil(t, chunk)
	chunk, err = s.convert(&dto.ClaudeResponse{Type: "message_stop"})
	require.NoError(t, err)
	require.Equal(t, "stop", *chunk.Choices[0].FinishReason)
	chunk, err = s.convert(&dto.ClaudeResponse{Type: "message_stop"})
	require.NoError(t, err)
	require.Nil(t, chunk)
}

func TestClaudeUsageDeltaDoesNotFinishChat(t *testing.T) {
	var state ClaudeResponseInfo
	usageEvent := &dto.ClaudeResponse{Type: "message_delta", Usage: &dto.ClaudeUsage{InputTokens: 10, OutputTokens: 3}}
	chunk, err := state.chat.convert(usageEvent)
	require.NoError(t, err)
	require.Nil(t, chunk)
	require.True(t, FormatClaudeResponseInfo(usageEvent, chunk, &state))
	require.True(t, state.Done)
	require.Equal(t, 13, state.Usage.TotalTokens)
	require.False(t, state.chat.finished)
}

func TestClaudeChatToolCompletion(t *testing.T) {
	for _, tc := range []struct {
		name, args, reason string
		close, valid       bool
	}{
		{"valid", `{"file":"deck.pptx"}`, "tool_use", true, true},
		{"implicit finish", `{}`, "", true, true},
		{"missing close", `{}`, "tool_use", false, false},
		{"broken json", `{"file":`, "tool_use", true, false},
		{"token limit", `{"file":`, "max_tokens", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &claudeChatStream{}
			index := common.GetPointer(3)
			start := &dto.ClaudeResponse{Type: "content_block_start", Index: index, ContentBlock: &dto.ClaudeMediaMessage{Type: "tool_use", Id: "call_1", Name: "write_file"}}
			chunk, err := s.convert(start)
			require.NoError(t, err)
			require.Equal(t, 0, *chunk.Choices[0].Delta.ToolCalls[0].Index)
			_, err = s.convert(&dto.ClaudeResponse{Type: "content_block_delta", Index: index, Delta: &dto.ClaudeMediaMessage{Type: "input_json_delta", PartialJson: &tc.args}})
			require.NoError(t, err)
			if tc.close {
				_, err = s.convert(&dto.ClaudeResponse{Type: "content_block_stop", Index: index})
				require.NoError(t, err)
			}
			end := &dto.ClaudeResponse{Type: "message_stop"}
			if tc.reason != "" {
				end = &dto.ClaudeResponse{Type: "message_delta", Delta: &dto.ClaudeMediaMessage{StopReason: &tc.reason}}
			}
			chunk, err = s.convert(end)
			if !tc.valid {
				require.Error(t, err)
				require.Nil(t, chunk)
				return
			}
			require.NoError(t, err)
			want := "tool_calls"
			if tc.reason == "max_tokens" {
				want = "length"
			}
			require.Equal(t, want, *chunk.Choices[0].FinishReason)
		})
	}
}
