package service

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/require"
)

func TestClaudeEmptyTextAndToolHistory(t *testing.T) {
	var req dto.ClaudeRequest
	require.NoError(t, common.UnmarshalJsonStr(`{"model":"test","messages":[{"role":"user","content":"hello"},{"role":"assistant","content":[{"type":"text","text":""},{"type":"text","text":"answer"},{"type":"tool_use","id":"k","name":"f","input":{}}]}]}`, &req))
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "test"}}
	got, err := ClaudeToOpenAIRequest(req, info)
	require.NoError(t, err)
	require.Len(t, got.Messages, 2)
	parts := got.Messages[1].ParseContent()
	require.Len(t, parts, 1)
	require.Equal(t, "answer", parts[0].Text)
	require.Equal(t, "k", got.Messages[1].ParseToolCalls()[0].ID)
}

func TestClaudeChatBlocks(t *testing.T) {
	info := &relaycommon.RelayInfo{ClaudeConvertInfo: &relaycommon.ClaudeConvertInfo{}}
	var events []*dto.ClaudeResponse
	push := func(delta string) error {
		var chunk dto.ChatCompletionsStreamResponse
		require.NoError(t, common.UnmarshalJsonStr(`{"choices":[{`+delta+`}]}`, &chunk))
		out, err := StreamResponseOpenAI2Claude(&chunk, info)
		events = append(events, out...)
		return err
	}
	require.NoError(t, push(`"delta":{"tool_calls":[{"index":7,"function":{"arguments":"{\"n\":"}},{"index":88,"id":"a","function":{"name":"first","arguments":"{}"}}]}`))
	require.NoError(t, push(`"delta":{"tool_calls":[{"index":7,"id":"b","function":{"name":"late","arguments":"1}"}},{"index":88,"id":"c","function":{"name":"third","arguments":"{}"}}]}`))
	require.NoError(t, push(`"delta":{},"finish_reason":"tool_calls"`))
	require.NoError(t, push(`"delta":{},"finish_reason":"tool_calls"`))
	var starts, stops []int
	var ids []string
	for _, e := range events {
		switch e.Type {
		case "content_block_start":
			starts = append(starts, e.GetIndex())
			ids = append(ids, e.ContentBlock.Id)
		case "content_block_stop":
			stops = append(stops, e.GetIndex())
		}
	}
	require.Equal(t, []int{0, 1, 2}, starts)
	require.Equal(t, starts, stops)
	require.Equal(t, []string{"a", "b", "c"}, ids)
	raw, _ := common.Marshal(events)
	require.Equal(t, 1, strings.Count(string(raw), "message_stop"))
	info.ClaudeConvertInfo = &relaycommon.ClaudeConvertInfo{}
	require.NoError(t, push(`"delta":{"tool_calls":[{"index":0,"id":"x","function":{"name":"bad","arguments":"{"}}]}`))
	require.Error(t, push(`"delta":{},"finish_reason":"tool_calls"`))
	require.False(t, info.ClaudeConvertInfo.Done)
}
