package openaicompat

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestChatAudioToResponses(t *testing.T) {
	var chat dto.GeneralOpenAIRequest
	require.NoError(t, common.UnmarshalJsonStr(`{"model":"test","messages":[{"role":"user","content":[{"type":"input_audio","input_audio":{"data":"YWJj","format":"mp3"}},{"type":"image_url","image_url":{"url":"data:image/png;base64,YQ==","detail":"low"}}]},{"role":"tool","tool_call_id":"tc1","content":[{"type":"text","text":"result"},{"type":"input_audio","input_audio":{"format":"AUDIO/WAV","data":"-_8"}}]}]}`, &chat))
	out, err := ChatCompletionsRequestToResponsesRequest(&chat)
	require.NoError(t, err)
	input := gjson.ParseBytes(out.Input)
	require.Equal(t, "data:audio/mpeg;base64,YWJj", input.Get("0.content.0.audio_url").Str)
	require.Equal(t, "low", input.Get("0.content.1.detail").Str)
	require.Equal(t, "tc1", input.Get("1.call_id").Str)
	require.Equal(t, "data:audio/wav;base64,+/8=", input.Get("1.output.1.audio_url").Str)
	chat.Messages[1].ToolCallId = ""
	_, err = ChatCompletionsRequestToResponsesRequest(&chat)
	require.Error(t, err)
}
