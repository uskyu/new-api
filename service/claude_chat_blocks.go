package service

import (
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/tidwall/gjson"
)

// A Chat index identifies a source tool, not a Claude block. Names and IDs
// may arrive after arguments, and some providers reuse a completed index.
func StreamResponseOpenAI2Claude(chunk *dto.ChatCompletionsStreamResponse, info *relaycommon.RelayInfo) ([]*dto.ClaudeResponse, error) {
	s := info.ClaudeConvertInfo
	if s.Done {
		return nil, nil
	}
	var events []*dto.ClaudeResponse
	if !s.Started {
		s.Started = true
		s.Tools = make(map[int]*relaycommon.ClaudeToolBlock)
		s.ToolIDs = make(map[string]int)
		events = append(events, &dto.ClaudeResponse{Type: "message_start", Message: &dto.ClaudeMediaMessage{Id: chunk.Id, Model: chunk.Model, Role: "assistant", Type: "message", Content: []any{}, Usage: &dto.ClaudeUsage{InputTokens: info.GetEstimatePromptTokens()}}})
	}
	if len(chunk.Choices) == 0 {
		return events, nil
	}
	choice := chunk.Choices[0]
	finish := choice.FinishReason != nil && *choice.FinishReason != ""
	if finish {
		s.FinishReason = *choice.FinishReason
	}
	truncated := finish && (s.FinishReason == "length" || s.FinishReason == "content_filter")
	closeBlocks := func() error {
		if s.LastMessagesType == relaycommon.LastMessageTypeTools {
			for _, tool := range s.Tools {
				if !truncated && (!tool.Started || !completeToolArgs(tool.Args.String())) {
					return errors.New("incomplete Chat tool arguments")
				}
			}
			for i := s.ToolCallBaseIndex; i < s.Index; i++ {
				events = append(events, generateStopBlock(i))
			}
			clear(s.Tools)
		} else if s.LastMessagesType == relaycommon.LastMessageTypeText || s.LastMessagesType == relaycommon.LastMessageTypeThinking {
			events = append(events, generateStopBlock(s.Index))
			s.Index++
		}
		s.LastMessagesType = relaycommon.LastMessageTypeNone
		return nil
	}
	for _, part := range []struct{ kind, value string }{{relaycommon.LastMessageTypeThinking, choice.Delta.GetReasoningContent()}, {relaycommon.LastMessageTypeText, choice.Delta.GetContentString()}} {
		if part.value == "" {
			continue
		}
		start, delta := &dto.ClaudeMediaMessage{Type: "text", Text: common.GetPointer("")}, &dto.ClaudeMediaMessage{Type: "text_delta", Text: common.GetPointer(part.value)}
		if part.kind == relaycommon.LastMessageTypeThinking {
			start = &dto.ClaudeMediaMessage{Type: "thinking", Thinking: common.GetPointer("")}
			delta = &dto.ClaudeMediaMessage{Type: "thinking_delta", Thinking: common.GetPointer(part.value)}
		}
		if s.LastMessagesType != part.kind {
			if err := closeBlocks(); err != nil {
				return nil, err
			}
			s.LastMessagesType = part.kind
			events = append(events, &dto.ClaudeResponse{Type: "content_block_start", Index: common.GetPointer(s.Index), ContentBlock: start})
		}
		events = append(events, &dto.ClaudeResponse{Type: "content_block_delta", Index: common.GetPointer(s.Index), Delta: delta})
	}
	for i, call := range choice.Delta.ToolCalls {
		if s.LastMessagesType != relaycommon.LastMessageTypeTools {
			if err := closeBlocks(); err != nil {
				return nil, err
			}
			s.LastMessagesType = relaycommon.LastMessageTypeTools
			s.ToolCallBaseIndex = s.Index
		}
		idx := i
		if call.Index != nil {
			idx = *call.Index
		}
		if idx < 0 {
			return nil, errors.New("negative Chat tool index")
		}
		tool := s.Tools[idx]
		if tool != nil && call.ID != "" && tool.ID != "" && tool.ID != call.ID {
			if !tool.Started || tool.Args.Len() == 0 || !completeToolArgs(tool.Args.String()) || call.Function.Name == "" {
				return nil, errors.New("ambiguous Chat tool index reuse")
			}
			tool = nil
		}
		if tool == nil {
			if len(s.Tools) >= 1024 {
				return nil, errors.New("too many parallel Chat tools")
			}
			tool = &relaycommon.ClaudeToolBlock{}
			s.Tools[idx] = tool
		}
		if call.ID != "" {
			if _, seen := s.ToolIDs[call.ID]; seen && call.ID != tool.ID {
				return nil, errors.New("repeated Chat tool ID")
			}
			tool.ID = call.ID
			s.ToolIDs[call.ID] = idx
		}
		if call.Function.Name != "" {
			if tool.Name != "" && tool.Name != call.Function.Name {
				return nil, errors.New("conflicting Chat tool names")
			}
			tool.Name = call.Function.Name
		}
		args := call.Function.Arguments
		if args != "" && strings.HasPrefix(strings.TrimSpace(args), "{") && args == tool.Args.String() && completeToolArgs(args) {
			args = ""
		}
		s.ToolBytes += len(args)
		if s.ToolBytes > 8<<20 {
			return nil, errors.New("Chat tool arguments exceed 8 MiB")
		}
		tool.Args.WriteString(args)
		if !tool.Started {
			if tool.ID == "" || tool.Name == "" {
				continue
			}
			tool.Started, tool.Block = true, s.Index
			s.Index++
			events = append(events, &dto.ClaudeResponse{Type: "content_block_start", Index: common.GetPointer(tool.Block), ContentBlock: &dto.ClaudeMediaMessage{Type: "tool_use", Id: tool.ID, Name: tool.Name, Input: map[string]any{}}})
			args = tool.Args.String()
		}
		if args != "" {
			events = append(events, &dto.ClaudeResponse{Type: "content_block_delta", Index: common.GetPointer(tool.Block), Delta: &dto.ClaudeMediaMessage{Type: "input_json_delta", PartialJson: common.GetPointer(args)}})
		}
	}
	if finish {
		if s.FinishReason == "tool_calls" && len(s.ToolIDs) == 0 {
			return nil, errors.New("Chat stopped without tools")
		}
		if err := closeBlocks(); err != nil {
			return nil, err
		}
		usage := chunk.Usage
		if usage == nil {
			usage = s.Usage
		}
		events = append(events, &dto.ClaudeResponse{Type: "message_delta", Usage: buildClaudeUsageFromOpenAIUsage(usage), Delta: &dto.ClaudeMediaMessage{StopReason: common.GetPointer(stopReasonOpenAI2Claude(s.FinishReason))}}, &dto.ClaudeResponse{Type: "message_stop"})
		s.Done = true
	}
	return events, nil
}

func completeToolArgs(args string) bool {
	return args == "" || (gjson.Valid(args) && gjson.Parse(args).IsObject())
}
