package dto

import (
	"testing"

	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestChatAudioCanonicalData(t *testing.T) {
	part := map[string]any{"data": "-_8", "format": "AUDIO/MPEG"}
	message := Message{Role: "user", Content: []any{map[string]any{"type": "input_audio", "input_audio": part}}}
	req := GeneralOpenAIRequest{Messages: []Message{message}}
	require.NoError(t, req.NormalizeChatAudio())
	require.Equal(t, "+/8=", part["data"])
	require.Equal(t, "mp3", part["format"])
	part["data"] = "https://example.invalid/a"
	require.Error(t, req.NormalizeChatAudio())
}

func TestResponsesAudioParts(t *testing.T) {
	for raw, want := range map[string]string{"mp3": "audio/mp3", " WAV ": "audio/wav", " AUDIO/MPEG ": "audio/mpeg", "": ""} {
		require.Equal(t, want, InputAudioMimeType(raw))
	}
	input := ` [ {"role":"user","content":[{"type":"input_text","text":"transcribe"},{"type":"input_audio","input_audio":{"data":"-_8","format":"mp3"},"custom":1234567890123456789}]}, {"type":"function_call_output","call_id":"t","output":[{"type":"input_audio","file_id":"file-a"}]}, {"type":"custom_tool_call_output","output":[{"type":"input_audio","audio_url":"data:audio/pcm;base64,YQ","format":{"type":"audio/pcm","sample_rate":16000}}]} ]`
	r := &OpenAIResponsesRequest{Input: []byte(input)}
	require.NoError(t, r.NormalizeInputAudio())
	require.True(t, gjson.ValidBytes(r.Input), string(r.Input))
	require.Equal(t, "data:audio/mpeg;base64,+/8=", gjson.GetBytes(r.Input, "0.content.1.audio_url").Str)
	require.False(t, gjson.GetBytes(r.Input, "0.content.1.input_audio").Exists())
	require.Equal(t, "1234567890123456789", gjson.GetBytes(r.Input, "0.content.1.custom").Raw)
	require.Equal(t, "data:audio/pcm;base64,YQ==", gjson.GetBytes(r.Input, "2.output.0.audio_url").Str)
	meta := r.GetTokenCountMeta()
	require.Equal(t, "transcribe", meta.CombineText)
	require.Len(t, meta.Files, 3)
	require.Nil(t, meta.Files[1].Source)
	require.Equal(t, types.FileTypeAudio, meta.Files[1].FileType)
	require.Equal(t, 16000, meta.Files[2].AudioSampleRate)
	before := string(r.Input)
	require.NoError(t, r.NormalizeInputAudio())
	require.Equal(t, before, string(r.Input))
}

func TestResponsesAudioRejectInvalid(t *testing.T) {
	for _, bad := range []string{`"file_id":"f","audio_url":"data:audio/wav;base64,YQ=="`, `"audio_url":"https://example.invalid/a"`, `"audio_url":"data:audio/pcm;base64,YQ=="`, `"file_id":"f","format":{"type":"audio/pcm","sample_rate":7999}`, `"input_audio":{"format":"mp3","data":"!!!!"}`} {
		r := &OpenAIResponsesRequest{Input: []byte(`[{"role":"user","content":[{"type":"input_audio",` + bad + `}]}]`)}
		require.ErrorAs(t, r.NormalizeInputAudio(), new(types.InputError), bad)
	}
}
