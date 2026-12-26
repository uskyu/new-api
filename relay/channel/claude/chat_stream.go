package claude

import (
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/tidwall/gjson"
)

// A Claude content block index includes text and thinking. Chat tool indices
// instead start at zero and count tools only. Never infer tool_calls from EOF.
type claudeChatStream struct {
	tools     map[int]*claudeChatTool
	finished  bool
	hasOutput bool
}

type claudeChatTool struct {
	index  int
	name   string
	id     string
	args   strings.Builder
	closed bool
}

func (s *claudeChatStream) convert(event *dto.ClaudeResponse) (*dto.ChatCompletionsStreamResponse, error) {
	if s.finished {
		return nil, nil
	}
	converted := *event
	index := event.GetIndex()
	switch event.Type {
	case "content_block_start":
		block := event.ContentBlock
		if block == nil || block.Type != "tool_use" {
			break
		}
		if event.Index == nil || index < 0 || strings.TrimSpace(block.Id) == "" || strings.TrimSpace(block.Name) == "" {
			return nil, errors.New("invalid Claude tool identity")
		}
		if s.tools == nil {
			s.tools = make(map[int]*claudeChatTool)
		}
		if existing := s.tools[index]; existing != nil {
			if existing.id == block.Id && existing.name == block.Name && !existing.closed {
				return nil, nil
			}
			return nil, errors.New("conflicting Claude tool block")
		}
		tool := &claudeChatTool{index: len(s.tools), id: block.Id, name: block.Name}
		s.tools[index] = tool
		converted.Index = &tool.index
	case "content_block_delta":
		if event.Delta == nil || event.Delta.Type != "input_json_delta" {
			break
		}
		tool := s.tools[index]
		if event.Index == nil || tool == nil || tool.closed || event.Delta.PartialJson == nil {
			return nil, errors.New("orphaned Claude tool arguments")
		}
		limit := constant.StreamScannerMaxBufferMB
		if limit <= 0 {
			limit = 64
		}
		if tool.args.Len()+len(*event.Delta.PartialJson) > limit<<20 {
			return nil, errors.New("Claude tool arguments exceed stream buffer limit")
		}
		tool.args.WriteString(*event.Delta.PartialJson)
		converted.Index = &tool.index
	case "content_block_stop":
		if tool := s.tools[index]; event.Index != nil && tool != nil {
			tool.closed = true
		}
		return nil, nil
	case "message_delta", "message_stop":
		reason := ""
		if event.Delta != nil && event.Delta.StopReason != nil {
			reason = *event.Delta.StopReason
		}
		if event.Type == "message_stop" && s.hasOutput {
			reason = "end_turn"
			if len(s.tools) > 0 {
				reason = "tool_use"
			}
			converted.Type = "message_delta"
			converted.Delta = &dto.ClaudeMediaMessage{StopReason: common.GetPointer(reason)}
		}
		if reason == "tool_use" || (reason == "end_turn" && len(s.tools) > 0) {
			if len(s.tools) == 0 {
				return nil, errors.New("Claude stopped without a tool block")
			}
			for _, tool := range s.tools {
				args := tool.args.String()
				if !tool.closed || args != "" && (!gjson.Valid(args) || !gjson.Parse(args).IsObject()) {
					return nil, errors.New("incomplete Claude tool arguments")
				}
			}
		}
	}
	chunk := StreamResponseClaude2OpenAI(&converted)
	if chunk != nil {
		for _, choice := range chunk.Choices {
			d := choice.Delta
			s.hasOutput = s.hasOutput || d.GetContentString() != "" || d.GetReasoningContent() != "" || len(d.ToolCalls) != 0
			s.finished = s.finished || choice.FinishReason != nil
		}
	}
	return chunk, nil
}
