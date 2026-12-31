package dto

import (
	"bytes"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Normalize only Chat content parts, not arbitrary tool argument objects.
func (r *GeneralOpenAIRequest) NormalizeChatAudio() error {
	for i := range r.Messages {
		parts, _ := r.Messages[i].Content.([]any)
		for _, raw := range parts {
			part, ok := raw.(map[string]any)
			if !ok || part["type"] != ContentTypeInputAudio {
				continue
			}
			audio, _ := part["input_audio"].(map[string]any)
			format, _ := audio["format"].(string)
			data, _ := audio["data"].(string)
			if format == "" || data == "" {
				return types.InputError("input_audio requires data and format")
			}
			switch audioContainer(format) {
			case "audio/mpeg":
				format = "mp3"
			case "audio/wav":
				format = "wav"
			default:
				continue // Leave vendor-specific formats alone.
			}
			if strings.HasPrefix(strings.TrimSpace(data), "data:") {
				url, err := AudioDataURL(data, format)
				if err != nil {
					return err
				}
				_, data, _ = strings.Cut(url, ",")
			} else {
				var err error
				data, err = common.NormalizeMediaBase64(data)
				if err != nil {
					return types.InputError("invalid Chat audio data")
				}
			}
			audio["data"], audio["format"] = data, format
			r.Messages[i].parsedContent = nil
		}
	}
	return nil
}

func (r *GeneralOpenAIRequest) RequiresChatAudio() bool {
	if r.RequestsAudioOutput() {
		return true
	}
	for _, m := range r.Messages {
		if len(m.Audio) > 0 && common.GetJsonType(m.Audio) != "null" {
			return true
		}
	}
	return false
}

func (r *GeneralOpenAIRequest) RequestsAudioOutput() bool {
	if len(r.Audio) > 0 && common.GetJsonType(r.Audio) != "null" {
		return true
	}
	for _, v := range gjson.ParseBytes(r.Modalities).Array() {
		if v.Str == "audio" {
			return true
		}
	}
	return false
}

func InputAudioMimeType(format string) string {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" || strings.HasPrefix(format, "audio/") {
		return format
	}
	return "audio/" + format
}

func audioContainer(mime string) string {
	switch InputAudioMimeType(mime) {
	case "audio/mp3", "audio/mpeg":
		return "audio/mpeg"
	case "audio/mp4", "audio/m4a":
		return "audio/mp4"
	case "audio/wav", "audio/x-wav":
		return "audio/wav"
	case "audio/ogg", "audio/pcm", "audio/webm":
		return InputAudioMimeType(mime)
	}
	return ""
}

// AudioDataURL does not fetch remote resources. Chat supplies the payload and
// format separately; Responses uses a data URL or an opaque uploaded file ID.
func AudioDataURL(data, format string) (string, error) {
	data = strings.TrimSpace(data)
	mime := audioContainer(format)
	if format != "" && mime == "" {
		return "", types.InputError("unsupported input_audio format")
	}
	payload := data
	if strings.HasPrefix(data, "data:") {
		header, body, ok := strings.Cut(data[5:], ",")
		typ, encoded := strings.CutSuffix(header, ";base64")
		parsed := audioContainer(typ)
		if !ok || !encoded || parsed == "" || (mime != "" && parsed != mime) {
			return "", types.InputError("invalid or conflicting input_audio data URL")
		}
		mime, payload = parsed, body
	}
	if mime == "" {
		return "", types.InputError("input_audio requires an audio format")
	}
	normalized, err := common.NormalizeMediaBase64(payload)
	if err != nil {
		return "", types.InputError("invalid input_audio base64 data")
	}
	prefix := "data:" + mime + ";base64,"
	if strings.HasPrefix(data, prefix) && data[len(prefix):] == normalized {
		return data, nil
	}
	return prefix + normalized, nil
}

func responseItemContent(item gjson.Result) gjson.Result {
	switch item.Get("type").Str {
	case "function_call_output", "custom_tool_call_output", "local_shell_call_output":
		return item.Get("output")
	default:
		return item.Get("content")
	}
}

func responseAudio(part gjson.Result) (source, format string, rate int) {
	source = part.Get("audio_url").Str
	format = part.Get("format.type").Str
	if format == "" {
		format = part.Get("format").Str
	}
	rate = int(part.Get("format.sample_rate").Int())
	if nested := part.Get("input_audio"); nested.IsObject() {
		source, format = nested.Get("data").Str, nested.Get("format").Str
	}
	if format == "" && strings.HasPrefix(source, "data:") {
		format, _, _ = strings.Cut(source[5:], ";")
	}
	return source, format, rate
}

func normalizedAudioPart(part gjson.Result) (string, error) {
	fileID, url, nested := part.Get("file_id"), part.Get("audio_url"), part.Get("input_audio")
	source, format, rate := responseAudio(part)
	if format != "" && audioContainer(format) == "" {
		return "", types.InputError("unsupported input_audio format")
	}
	if audioContainer(format) == "audio/pcm" {
		sample := part.Get("format.sample_rate")
		if sample.Type != gjson.Number || sample.Float() != float64(rate) || rate < 8000 || rate > 48000 {
			return "", types.InputError("PCM requires an integer sample_rate from 8000 to 48000")
		}
	} else if part.Get("format.sample_rate").Exists() {
		return "", types.InputError("sample_rate is only supported for PCM")
	}
	if fileID.Exists() {
		if strings.TrimSpace(fileID.Str) == "" || url.Exists() || nested.Exists() {
			return "", types.InputError("input_audio requires exactly one of audio_url or file_id")
		}
		return part.Raw, nil
	}
	if url.Exists() == nested.Exists() || (url.Exists() && !strings.HasPrefix(strings.TrimSpace(url.Str), "data:audio/")) {
		return "", types.InputError("input_audio requires an inline audio data URL or file_id")
	}
	normalized, err := AudioDataURL(source, format)
	if err != nil || normalized == url.Str {
		return part.Raw, err
	}
	out := part.Raw
	if nested.Exists() {
		out, err = sjson.Delete(out, "input_audio")
		if err != nil {
			return "", err
		}
	}
	return sjson.Set(out, "audio_url", normalized)
}

// Only visit protocol parts, never arbitrary keys inside tool arguments. Copy
// untouched spans verbatim so large media and numeric IDs are not re-encoded.
func (r *OpenAIResponsesRequest) NormalizeInputAudio() error {
	if !bytes.Contains(r.Input, []byte("input_audio")) {
		return nil
	}
	var out bytes.Buffer
	var failure error
	pos := 0
	gjson.ParseBytes(r.Input).ForEach(func(_, item gjson.Result) bool {
		content := responseItemContent(item)
		if !content.IsArray() {
			return true
		}
		content.ForEach(func(_, part gjson.Result) bool {
			if part.Get("type").Str != ContentTypeInputAudio {
				return true
			}
			normalized, err := normalizedAudioPart(part)
			if err != nil {
				failure = err
				return false
			}
			if normalized != part.Raw {
				if part.Index < pos || part.Index+len(part.Raw) > len(r.Input) {
					failure = types.InputError("invalid audio content position")
					return false
				}
				out.Write(r.Input[pos:part.Index])
				out.WriteString(normalized)
				pos = part.Index + len(part.Raw)
			}
			return true
		})
		return failure == nil
	})
	if failure == nil && pos > 0 {
		out.Write(r.Input[pos:])
		r.Input = out.Bytes()
	}
	return failure
}
