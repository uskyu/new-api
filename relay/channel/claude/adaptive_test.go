package claude

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/setting/reasoning"
	"github.com/stretchr/testify/require"
)

func TestClaudeAdaptive56Requests(t *testing.T) {
	for _, tc := range []struct{ model, effort, wantModel, wantEffort string }{
		{"claude-opus-5-6-max", "low", "claude-opus-5-6", "max"},
		{"claude-sonnet-5-6", "high", "claude-sonnet-5-6", "high"},
		{"claude-sonnet-5-6-20261223", "none", "claude-sonnet-5-6-20261223", "low"},
	} {
		t.Run(tc.model, func(t *testing.T) {
			req := dto.GeneralOpenAIRequest{Model: tc.model, ReasoningEffort: tc.effort, Temperature: common.GetPointer(0.0), TopP: common.GetPointer(0.0), TopK: common.GetPointer(0), MaxTokens: common.GetPointer(uint(256)), Messages: []dto.Message{{Role: "user", Content: "hi"}}}
			got, err := RequestOpenAI2ClaudeMessage(nil, req)
			require.NoError(t, err)
			require.Equal(t, tc.wantModel, got.Model)
			require.NotNil(t, got.Thinking)
			require.Equal(t, "adaptive", got.Thinking.Type)
			require.Nil(t, got.Thinking.BudgetTokens)
			require.Equal(t, tc.wantEffort, got.GetEfforts())
			require.Nil(t, got.Temperature)
			require.Nil(t, got.TopP)
			require.Nil(t, got.TopK)
			require.Equal(t, uint(256), *got.MaxTokens)
		})
	}
	var req dto.ClaudeRequest
	require.NoError(t, common.UnmarshalJsonStr(`{"model":"claude-opus-5-6-xhigh","thinking":{"type":"adaptive","display":"omitted","block_binding":{"prefix_mismatch_behavior":"drop_block"}},"output_config":{"format":{"type":"json_schema"}}}`, &req))
	ok, err := reasoning.ApplyClaude56(&req, "")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "omitted", req.Thinking.Display)
	require.NotEmpty(t, req.Thinking.BlockBinding)
	require.JSONEq(t, `{"format":{"type":"json_schema"},"effort":"xhigh"}`, string(req.OutputConfig))
	alias := dto.ClaudeRequest{Model: "claude-sonnet-5-6-custom", Temperature: common.GetPointer(0.0)}
	ok, err = reasoning.ApplyClaude56(&alias, "high")
	require.NoError(t, err)
	require.False(t, ok)
	require.NotNil(t, alias.Temperature)
}
