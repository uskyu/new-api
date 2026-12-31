package helper

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// ResponsesBridge writes native Responses envelopes for non-OpenAI channels.
// The provider owns billing usage and must explicitly confirm completion.
type ResponsesBridge struct {
	c       *gin.Context
	info    *relaycommon.RelayInfo
	id      string
	created int64
	seq     int
	output  []gin.H
	kind    string
	text    strings.Builder
	toolIDs map[string]bool
	err     error
}

func NewResponsesBridge(c *gin.Context, info *relaycommon.RelayInfo) *ResponsesBridge {
	return &ResponsesBridge{c: c, info: info, id: "resp_" + common.GetUUID(), created: common.GetTimestamp(), output: []gin.H{}, toolIDs: make(map[string]bool)}
}

func (b *ResponsesBridge) envelope(status string) gin.H {
	return gin.H{"id": b.id, "object": "response", "created_at": b.created, "model": b.info.UpstreamModelName, "status": status, "output": b.output}
}

func (b *ResponsesBridge) emit(event string, fields gin.H) {
	if !b.info.IsStream || b.err != nil {
		return
	}
	fields["type"], fields["sequence_number"] = event, b.seq
	b.seq++
	data, err := common.Marshal(fields)
	if err == nil {
		err = ResponseChunkData(b.c, dto.ResponsesStreamResponse{Type: event}, string(data))
	}
	if err != nil {
		b.err = err
		return
	}
	if s := b.info.StreamStatus; s != nil {
		s.DownstreamStarted = true
	}
}

func (b *ResponsesBridge) Start() error {
	if b.seq == 0 {
		b.emit("response.created", gin.H{"response": b.envelope("in_progress")})
	}
	return b.err
}

func (b *ResponsesBridge) Text(value string, thinking bool) error {
	if value == "" {
		return b.err
	}
	if err := b.Start(); err != nil {
		return err
	}
	kind, partType, partEvent, textEvent, key := "message", "output_text", "content_part", "output_text", "content_index"
	if thinking {
		kind, partType, partEvent, textEvent, key = "reasoning", "summary_text", "reasoning_summary_part", "reasoning_summary_text", "summary_index"
	}
	if b.kind != kind {
		b.closeText()
		b.kind = kind
		i := len(b.output)
		item := gin.H{"type": kind, "id": fmt.Sprintf("msg_%s_%d", b.id, i), "role": "assistant", "content": []gin.H{}, "status": "in_progress"}
		part := gin.H{"type": partType, "text": "", "annotations": []any{}}
		if thinking {
			item = gin.H{"type": kind, "id": fmt.Sprintf("rs_%s_%d", b.id, i), "summary": []gin.H{}}
			delete(part, "annotations")
		}
		b.output = append(b.output, item)
		b.emit("response.output_item.added", gin.H{"output_index": i, "item": item})
		b.emit("response."+partEvent+".added", gin.H{"output_index": i, "item_id": item["id"], key: 0, "part": part})
	}
	i := len(b.output) - 1
	b.text.WriteString(value)
	b.emit("response."+textEvent+".delta", gin.H{"output_index": i, "item_id": b.output[i]["id"], key: 0, "delta": value})
	return b.err
}

func (b *ResponsesBridge) closeText() {
	if b.kind == "" {
		return
	}
	i := len(b.output) - 1
	item, text := b.output[i], b.text.String()
	partEvent, textEvent, key := "content_part", "output_text", "content_index"
	part := gin.H{"type": "output_text", "text": text, "annotations": []any{}}
	if b.kind == "reasoning" {
		partEvent, textEvent, key = "reasoning_summary_part", "reasoning_summary_text", "summary_index"
		part = gin.H{"type": "summary_text", "text": text}
		item["summary"] = []gin.H{part}
	} else {
		item["content"], item["status"] = []gin.H{part}, "completed"
	}
	b.emit("response."+textEvent+".done", gin.H{"output_index": i, "item_id": item["id"], key: 0, "text": text})
	b.emit("response."+partEvent+".done", gin.H{"output_index": i, "item_id": item["id"], key: 0, "part": part})
	b.emit("response.output_item.done", gin.H{"output_index": i, "item": item})
	b.kind = ""
	b.text.Reset()
}

// Only call after the upstream has closed the tool and verified its arguments.
func (b *ResponsesBridge) Tool(id, name, args string) error {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(name) == "" || b.toolIDs[id] || !gjson.Valid(args) || !gjson.Parse(args).IsObject() {
		return errors.New("invalid or duplicate upstream tool call")
	}
	b.toolIDs[id] = true
	if err := b.Start(); err != nil {
		return err
	}
	b.closeText()
	i := len(b.output)
	itemID := fmt.Sprintf("fc_%s_%d", b.id, i)
	item := gin.H{"type": "function_call", "id": itemID, "call_id": id, "name": name, "arguments": "", "status": "in_progress"}
	b.emit("response.output_item.added", gin.H{"output_index": i, "item": item})
	b.emit("response.function_call_arguments.delta", gin.H{"output_index": i, "item_id": itemID, "delta": args})
	b.emit("response.function_call_arguments.done", gin.H{"output_index": i, "item_id": itemID, "arguments": args, "name": name})
	item["status"], item["arguments"] = "completed", args
	b.output = append(b.output, item)
	b.emit("response.output_item.done", gin.H{"output_index": i, "item": item})
	return b.err
}

func (b *ResponsesBridge) Finish(reason string, usage dto.Usage) ([]byte, error) {
	status, detail := "completed", ""
	switch reason {
	case "stop", "end_turn", "stop_sequence", "STOP":
	case "tool_use", "tool_calls":
		if len(b.toolIDs) == 0 {
			return nil, errors.New("missing upstream tool call")
		}
	case "length", "max_tokens", "MAX_TOKENS", "model_context_window_exceeded":
		status, detail = "incomplete", "max_output_tokens"
	case "content_filter", "refusal", "SAFETY", "RECITATION", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII":
		status, detail = "incomplete", "content_filter"
	default:
		return nil, errors.New("missing or unsupported upstream stop reason")
	}
	if len(b.output) == 0 && status == "completed" {
		return nil, errors.New("empty upstream response")
	}
	if err := b.Start(); err != nil {
		return nil, err
	}
	b.closeText()
	resp := b.envelope(status)
	if detail != "" {
		resp["incomplete_details"] = gin.H{"reason": detail}
	}
	resp["usage"] = gin.H{"input_tokens": usage.PromptTokens, "output_tokens": usage.CompletionTokens, "total_tokens": usage.PromptTokens + usage.CompletionTokens, "input_tokens_details": usage.PromptTokensDetails, "output_tokens_details": usage.CompletionTokenDetails}
	if !b.info.IsStream {
		return common.Marshal(resp)
	}
	b.emit("response."+status, gin.H{"response": resp})
	if b.err == nil {
		b.info.StreamStatus.Responses.Outcome = status
	}
	return nil, b.err
}

// Once a stream is visible, an error cannot trigger another channel or refund
// already incurred usage. Return the original provider counters for settlement.
func (b *ResponsesBridge) Fail(err error, usage *dto.Usage) (*dto.Usage, *types.NewAPIError) {
	s := b.info.StreamStatus
	if s == nil || s.Responses == nil || (!s.DownstreamStarted && b.err == nil && (usage == nil || usage.TotalTokens == 0)) {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
	}
	s.RecordError(err.Error())
	p := s.Responses
	p.Outcome = "failed"
	p.WriteFailed = b.err != nil
	if !p.WriteFailed && !requestContextDone(b.c) {
		p.WriteFailed = ResponsesFailure(b.c, b.id, "upstream_error", "Upstream response was interrupted or invalid") != nil
	}
	return usage, nil
}
