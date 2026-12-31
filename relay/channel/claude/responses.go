package claude

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func claudeResponsesJSON(c *gin.Context, info *relaycommon.RelayInfo, msg *dto.ClaudeResponse, raw []byte, usage *dto.Usage) ([]byte, error) {
	out := helper.NewResponsesBridge(c, info)
	for i, block := range msg.Content {
		var err error
		switch block.Type {
		case "text":
			err = out.Text(block.GetText(), false)
		case "thinking":
			if block.Thinking != nil {
				err = out.Text(*block.Thinking, true)
			}
		case "redacted_thinking":
			continue
		case "tool_use":
			if msg.StopReason == "tool_use" || msg.StopReason == "end_turn" {
				// Don't round tool IDs or decimal arguments through float64.
				args := gjson.GetBytes(raw, fmt.Sprintf("content.%d.input", i)).Raw
				err = out.Tool(block.Id, block.Name, args)
			}
		default:
			return nil, errors.New("unsupported Claude output block")
		}
		if err != nil {
			return nil, err
		}
	}
	return out.Finish(msg.StopReason, buildOpenAIStyleUsageFromClaudeUsage(usage))
}

func claudeResponsesStream(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (*dto.Usage, *types.NewAPIError) {
	out := helper.NewResponsesBridge(c, info)
	state := &ClaudeResponseInfo{Usage: &dto.Usage{}, Model: info.UpstreamModelName}
	var started, stopped bool
	var reason string
	var order []int
	var failure error
	open := map[int]string{}
	initial := map[int]string{}
	consume := func(data string) error {
		var event dto.ClaudeResponse
		if common.UnmarshalJsonStr(data, &event) != nil || event.Type == "error" || event.GetClaudeError() != nil {
			return errors.New("invalid or failed Claude event")
		}
		info.StreamStatus.Responses.Observe(event.Type, len(data))
		FormatClaudeResponseInfo(&event, nil, state)
		i := event.GetIndex()
		switch event.Type {
		case "ping":
			return nil
		case "message_start":
			if started || event.Message == nil {
				return errors.New("invalid Claude message start")
			}
			started = true
			return out.Start()
		case "content_block_start":
			block := event.ContentBlock
			if !started || block == nil || event.Index == nil || i < 0 || open[i] != "" || reason != "" {
				return errors.New("invalid Claude block start")
			}
			switch block.Type {
			case "text", "thinking", "redacted_thinking":
			case "tool_use":
				order = append(order, i)
				initial[i] = gjson.Get(data, "content_block.input").Raw
			default:
				return errors.New("unsupported Claude output block")
			}
			open[i] = block.Type
		case "content_block_delta":
			if event.Index == nil || event.Delta == nil || open[i] == "" || reason != "" {
				return errors.New("invalid Claude block delta")
			}
			switch event.Delta.Type {
			case "input_json_delta":
				if open[i] != "tool_use" {
					return errors.New("misplaced Claude tool delta")
				}
			case "text_delta":
				if open[i] != "text" {
					return errors.New("misplaced Claude text")
				}
			case "thinking_delta", "signature_delta":
				if open[i] != "thinking" {
					return errors.New("misplaced Claude thinking")
				}
			default:
				return errors.New("unsupported Claude delta")
			}
		case "content_block_stop":
			if event.Index == nil || open[i] == "" {
				return errors.New("orphaned Claude block stop")
			}
			delete(open, i)
		case "message_delta":
			if event.Delta != nil && event.Delta.StopReason != nil {
				if reason != "" && reason != *event.Delta.StopReason {
					return errors.New("conflicting Claude stop reasons")
				}
				reason = *event.Delta.StopReason
				maybeMarkClaudeRefusal(c, reason)
			}
		case "message_stop":
			if !started || len(open) != 0 {
				return errors.New("unclosed Claude message or block")
			}
			stopped = true
			if reason == "" {
				reason = "end_turn"
			}
		default:
			return errors.New("unexpected Claude event")
		}
		chunk, err := state.chat.convert(&event)
		if err != nil {
			return err
		}
		if chunk != nil {
			for _, choice := range chunk.Choices {
				if err = out.Text(choice.Delta.GetReasoningContent(), true); err != nil {
					return err
				}
				if err = out.Text(choice.Delta.GetContentString(), false); err != nil {
					return err
				}
			}
		}
		return nil
	}
	var apiErr *types.NewAPIError
	finalize := func() {
		if state.ResponseText.Len() > 0 || state.chat.hasOutput {
			completeClaudeStreamUsage(c, info, state)
		}
		state.Usage.TotalTokens = state.Usage.PromptTokens + state.Usage.CompletionTokens
		if failure == nil && !stopped {
			failure = errors.New("Claude stream ended before message_stop")
		}
		if failure == nil && (reason == "tool_use" || reason == "end_turn") {
			for _, index := range order {
				tool := state.chat.tools[index]
				if tool == nil || !tool.closed {
					failure = errors.New("unfinished Claude tool")
					break
				}
				args := tool.args.String()
				if args == "" {
					args = initial[index]
				} else if first := strings.TrimSpace(initial[index]); first != "" && first != "{}" {
					failure = errors.New("conflicting Claude tool inputs")
					break
				}
				if failure = out.Tool(tool.id, tool.name, args); failure != nil {
					break
				}
			}
		}
		if failure == nil {
			_, failure = out.Finish(reason, buildOpenAIStyleUsageFromClaudeUsage(state.Usage))
		}
		if failure != nil {
			state.Usage, apiErr = out.Fail(failure, state.Usage)
		}
	}
	helper.StreamScannerHandlerWithOptions(c, resp, info, helper.StreamScannerOptions{Responses: true, BeforeSummary: finalize}, func(data string, sr *helper.StreamResult) {
		failure = consume(data)
		if failure != nil {
			sr.Stop(failure)
		} else if stopped {
			sr.Done()
		}
	})
	return state.Usage, apiErr
}
