package reasoning

import (
	"strings"
	"time"

	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/tidwall/sjson"
)

// ApplyClaude56 handles only known adaptive-only models. Keep other vendors'
// aliases, explicit client controls and unrelated output_config fields intact.
func ApplyClaude56(req *dto.ClaudeRequest, effort string) (bool, error) {
	model, suffix, _ := TrimEffortSuffix(req.Model)
	if model == req.Model && model_setting.GetClaudeSettings().ThinkingAdapterEnabled {
		model = strings.TrimSuffix(req.Model, "-thinking")
	}
	if model != req.Model && model_setting.ShouldPreserveThinkingSuffix(req.Model) {
		return false, nil
	}
	if !claude56Model(model) {
		return false, nil
	}
	if suffix != "" {
		effort = suffix
	}
	if effort == "" {
		effort = req.GetEfforts()
	}
	if effort == "minimal" {
		effort = "low"
	}
	req.Temperature, req.TopP, req.TopK = nil, nil, nil
	if (req.Thinking != nil && req.Thinking.Type == "disabled") || effort == "none" {
		// These models cannot disable thinking. Match the upstream low-effort
		// fallback instead of transmitting an unsupported disabled setting.
		effort = "low"
	}
	if req.Thinking != nil || effort != "" || model != req.Model {
		if req.Thinking == nil {
			req.Thinking = &dto.Thinking{}
		}
		req.Thinking.Type = "adaptive"
		req.Thinking.BudgetTokens = nil
	}
	if effort != "" {
		config, err := sjson.SetBytes(req.OutputConfig, "effort", effort)
		if err != nil {
			return true, err
		}
		req.OutputConfig = config
	}
	req.Model = model
	return true, nil
}

func claude56Model(model string) bool {
	for _, base := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
		if model == base {
			return true
		}
		if date, ok := strings.CutPrefix(model, base+"-"); ok {
			_, err := time.Parse("20060102", date)
			return err == nil
		}
	}
	return false
}
