package openaicompat

import (
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/dto"
)

func responsesMediaPart(part dto.MediaContent) (map[string]any, error) {
	switch part.Type {
	case dto.ContentTypeImageURL:
		image := part.GetImageMedia()
		if image == nil {
			return nil, errors.New("missing image_url")
		}
		out := map[string]any{"type": "input_image"}
		if image.Url != "" {
			out["image_url"] = image.Url
		} else if image.FileID != "" {
			out["file_id"] = image.FileID
		} else {
			return nil, errors.New("missing image data")
		}
		if image.Detail != "" {
			out["detail"] = image.Detail
		}
		return out, nil
	case dto.ContentTypeInputAudio:
		audio := part.GetInputAudio()
		if audio == nil || dto.InputAudioMimeType(audio.Format) == "audio/pcm" {
			return nil, errors.New("Chat input_audio requires encoded audio with a format")
		}
		url, err := dto.AudioDataURL(audio.Data, audio.Format)
		if err != nil {
			return nil, err
		}
		return map[string]any{"type": "input_audio", "audio_url": url}, nil
	case dto.ContentTypeFile:
		file := part.GetFile()
		if file == nil {
			return nil, errors.New("missing file")
		}
		if file.FileId != "" {
			return map[string]any{"type": "input_file", "file_id": file.FileId}, nil
		}
		if file.FileData == "" {
			return nil, errors.New("missing file data")
		}
		return map[string]any{"type": "input_file", "file_data": file.FileData, "filename": file.FileName}, nil
	case dto.ContentTypeText:
		return map[string]any{"type": "input_text", "text": part.Text}, nil
	}
	return nil, errors.New("unsupported tool output content type")
}

func responsesToolMedia(msg *dto.Message) ([]map[string]any, bool, error) {
	parts := msg.ParseContent()
	found := false
	for _, p := range parts {
		found = found || p.Type != dto.ContentTypeText
	}
	if !found {
		return nil, false, nil
	}
	if strings.TrimSpace(msg.ToolCallId) == "" {
		return nil, false, errors.New("media tool output requires tool_call_id")
	}
	if raw, ok := msg.Content.([]any); ok && len(raw) != len(parts) {
		return nil, false, errors.New("unsupported content mixed with tool media")
	}
	out := make([]map[string]any, 0, len(parts))
	for _, part := range parts {
		p, err := responsesMediaPart(part)
		if err != nil {
			return nil, false, err
		}
		out = append(out, p)
	}
	return out, true, nil
}
