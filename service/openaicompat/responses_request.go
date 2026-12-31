package openaicompat

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/types"
	"github.com/tidwall/gjson"
)

// ResponsesToChatRequest is the common, stateless subset used by the Claude
// and Gemini adapters. Provider-owned IDs cannot be resolved on another API.
func ResponsesToChatRequest(req *dto.OpenAIResponsesRequest) (*dto.GeneralOpenAIRequest, error) {
	if req == nil {
		return nil, types.InputError("missing Responses request")
	}
	if req.PreviousResponseID != "" || (len(req.Conversation) != 0 && common.GetJsonType(req.Conversation) != "null") || (len(req.Prompt) != 0 && common.GetJsonType(req.Prompt) != "null") {
		return nil, types.InputError("this channel requires inline history instead of stored Responses state")
	}
	chat := &dto.GeneralOpenAIRequest{Model: req.Model, Stream: req.Stream, MaxTokens: req.MaxOutputTokens, Temperature: req.Temperature, TopP: req.TopP}
	if format := gjson.GetBytes(req.Text, "format.type").Str; format != "" && format != "text" {
		return nil, types.InputError("this channel cannot enforce the requested Responses output format")
	}
	if gjson.GetBytes(req.PromptCacheOptions, "prewarm").Bool() {
		return nil, types.InputError("cache prewarming cannot be converted to generation")
	}
	if req.Reasoning != nil {
		chat.ReasoningEffort = req.Reasoning.Effort
	}
	if len(req.ParallelToolCalls) > 0 && common.Unmarshal(req.ParallelToolCalls, &chat.ParallelTooCalls) != nil {
		return nil, types.InputError("invalid parallel_tool_calls")
	}
	if len(req.Instructions) > 0 {
		instructions := gjson.ParseBytes(req.Instructions)
		if instructions.Type != gjson.String && instructions.Type != gjson.Null {
			return nil, types.InputError("this channel expects text instructions")
		}
		if instructions.Str != "" {
			chat.Messages = append(chat.Messages, dto.Message{Role: "system", Content: instructions.Str})
		}
	}
	if len(req.Tools) > 0 {
		var tools []struct {
			Type        string         `json:"type"`
			Name        string         `json:"name"`
			Description string         `json:"description"`
			Parameters  map[string]any `json:"parameters"`
			Strict      *bool          `json:"strict"`
		}
		if common.Unmarshal(req.Tools, &tools) != nil {
			return nil, types.InputError("invalid Responses tools")
		}
		for _, tool := range tools {
			if tool.Strict != nil && *tool.Strict {
				return nil, types.InputError("this channel cannot guarantee strict Responses tool schemas")
			}
			if tool.Type != "function" || strings.TrimSpace(tool.Name) == "" {
				return nil, types.InputError("this channel only supports named function tools")
			}
			chat.Tools = append(chat.Tools, dto.ToolCallRequest{Type: "function", Function: dto.FunctionRequest{Name: tool.Name, Description: tool.Description, Parameters: tool.Parameters}})
		}
	}
	if choice := gjson.ParseBytes(req.ToolChoice); choice.Exists() {
		switch {
		case choice.Type == gjson.String:
			chat.ToolChoice = choice.Str
		case choice.Get("type").Str == "function" && choice.Get("name").Str != "":
			chat.ToolChoice = map[string]any{"type": "function", "function": map[string]any{"name": choice.Get("name").Str}}
		case choice.Type != gjson.Null:
			return nil, types.InputError("unsupported Responses tool_choice")
		}
	}
	input := gjson.ParseBytes(req.Input)
	if input.Type == gjson.String && input.Str != "" {
		chat.Messages = append(chat.Messages, dto.Message{Role: "user", Content: input.Str})
		return chat, nil
	}
	if !input.IsArray() {
		return nil, types.InputError("Responses input must be text or an array")
	}
	calls := make(map[string]string)
	var history []dto.ToolCallRequest
	flush := func() {
		if len(history) == 0 {
			return
		}
		msg := dto.Message{Role: "assistant"}
		msg.SetToolCalls(history)
		chat.Messages = append(chat.Messages, msg)
		history = nil
	}
	for _, item := range input.Array() {
		id := item.Get("call_id").Str
		switch item.Get("type").Str {
		case "function_call":
			name, args := item.Get("name").Str, item.Get("arguments").String()
			if id == "" || name == "" || calls[id] != "" || !gjson.Valid(args) || !gjson.Parse(args).IsObject() {
				return nil, types.InputError("invalid Responses function call")
			}
			calls[id] = name
			history = append(history, dto.ToolCallRequest{ID: id, Type: "function", Function: dto.FunctionRequest{Name: name, Arguments: args}})
		case "function_call_output":
			flush()
			name := calls[id]
			if name == "" {
				return nil, types.InputError("tool output requires a matching function call")
			}
			delete(calls, id)
			output := item.Get("output")
			if output.Type == gjson.String {
				chat.Messages = append(chat.Messages, dto.Message{Role: "tool", ToolCallId: id, Name: &name, Content: output.Str})
				continue
			}
			parts, err := responsesChatParts(output)
			if err != nil {
				return nil, err
			}
			var texts []string
			var media []dto.MediaContent
			for _, p := range parts {
				if p.Type == "text" {
					texts = append(texts, p.Text)
				} else {
					media = append(media, p)
				}
			}
			chat.Messages = append(chat.Messages, dto.Message{Role: "tool", ToolCallId: id, Name: &name, Content: strings.Join(texts, "\n")})
			if len(media) > 0 {
				chat.Messages = append(chat.Messages, dto.Message{Role: "user", Content: media})
			}
		case "reasoning":
			// Opaque model reasoning is not user-visible assistant content.
			continue
		case "", "message":
			flush()
			role := item.Get("role").Str
			if role == "developer" {
				role = "system"
			}
			if role != "user" && role != "assistant" && role != "system" {
				return nil, types.InputError("invalid Responses message role")
			}
			content := item.Get("content")
			if content.Type == gjson.String {
				if content.Str != "" {
					chat.Messages = append(chat.Messages, dto.Message{Role: role, Content: content.Str})
				}
				continue
			}
			parts, err := responsesChatParts(content)
			if err != nil {
				return nil, err
			}
			if role == "system" {
				var text []string
				for _, p := range parts {
					if p.Type != "text" {
						return nil, types.InputError("system instructions cannot carry media")
					}
					text = append(text, p.Text)
				}
				chat.Messages = append(chat.Messages, dto.Message{Role: role, Content: strings.Join(text, "\n")})
			} else if len(parts) > 0 {
				chat.Messages = append(chat.Messages, dto.Message{Role: role, Content: parts})
			}
		default:
			return nil, types.InputError("unsupported Responses input item for this channel")
		}
	}
	flush()
	if len(calls) > 0 {
		return nil, types.InputError("missing function call output")
	}
	for _, m := range chat.Messages {
		if m.Role == "user" {
			return chat, nil
		}
	}
	return nil, types.InputError("missing user message for this channel")
}

func responsesChatParts(content gjson.Result) ([]dto.MediaContent, error) {
	if !content.IsArray() {
		return nil, types.InputError("invalid Responses message content")
	}
	var parts []dto.MediaContent
	for _, p := range content.Array() {
		switch p.Get("type").Str {
		case "text", "input_text", "output_text", "refusal":
			text := p.Get("text").Str
			if p.Get("type").Str == "refusal" {
				text = p.Get("refusal").Str
			}
			if text != "" {
				parts = append(parts, dto.MediaContent{Type: "text", Text: text})
			}
		case "input_image":
			url := p.Get("image_url").Str
			if url == "" {
				url = p.Get("image_url.url").Str
			}
			if url == "" {
				return nil, types.InputError("this channel requires image_url")
			}
			parts = append(parts, dto.MediaContent{Type: dto.ContentTypeImageURL, ImageUrl: &dto.MessageImageUrl{Url: url, Detail: p.Get("detail").Str}})
		case "input_file":
			data := p.Get("file_data").Str
			if data == "" {
				return nil, types.InputError("this channel requires inline file_data")
			}
			parts = append(parts, dto.MediaContent{Type: dto.ContentTypeFile, File: &dto.MessageFile{FileName: p.Get("filename").Str, FileData: data}})
		case "input_audio":
			url := p.Get("audio_url").Str
			header, data, ok := strings.Cut(url, ";base64,")
			if !ok || !strings.HasPrefix(header, "data:audio/") || header == "data:audio/pcm" {
				return nil, types.InputError("this channel requires inline, encoded audio")
			}
			parts = append(parts, dto.MediaContent{Type: dto.ContentTypeInputAudio, InputAudio: &dto.MessageInputAudio{Data: data, Format: header[5:]}})
		default:
			return nil, types.InputError("unsupported Responses content for this channel")
		}
	}
	return parts, nil
}
