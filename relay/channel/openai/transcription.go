package openai

import (
	"errors"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// The transcription API uses input_token_details (singular), unlike Responses.
func transcriptionUsage(data string) *dto.Usage {
	raw := gjson.Get(data, "usage")
	if !raw.IsObject() {
		return nil
	}
	var usage dto.Usage
	if common.UnmarshalJsonStr(raw.Raw, &usage) != nil {
		return nil
	}
	if detail := raw.Get("input_token_details"); detail.IsObject() && usage.InputTokensDetails == nil {
		if common.UnmarshalJsonStr(detail.Raw, &usage.InputTokensDetails) != nil {
			return nil
		}
	}
	usage.NormalizeResponsesUsage()
	if usage.TotalTokens <= 0 {
		return nil
	}
	if usage.PromptTokensDetails.AudioTokens > 0 && usage.CompletionTokenDetails.TextTokens == 0 {
		usage.CompletionTokenDetails.TextTokens = max(0, usage.CompletionTokens-usage.CompletionTokenDetails.AudioTokens)
	}
	return &usage
}

func transcriptionStream(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (*types.NewAPIError, *dto.Usage) {
	var actual *dto.Usage
	var failed, finished, reported bool
	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {
		if !gjson.Valid(data) || !gjson.Parse(data).IsObject() {
			failed = true
			sr.Stop(errors.New("invalid transcription event"))
			return
		}
		if counters := transcriptionUsage(data); counters != nil {
			actual = counters
		}
		typ := gjson.Get(data, "type").Str
		issue := gjson.Get(data, "error")
		failed = typ == "error" || typ == "transcript.text.failed" || issue.IsObject() || issue.Str != ""
		reported = failed
		finished = typ == "transcript.text.done" && !failed
		if err := helper.StringData(c, data); err != nil {
			reported = true
			failed = true
			sr.Stop(err)
			return
		}
		if failed {
			sr.Stop(errors.New("upstream transcription failed"))
		} else if finished {
			sr.Done()
		}
	})
	status := info.StreamStatus
	if !finished && !failed && status.EndReason == relaycommon.StreamEndReasonDone {
		finished = true
		if err := helper.StringData(c, "[DONE]"); err != nil {
			status.RecordError("transcription end write failed")
		}
	}
	if !finished && !failed {
		status.RecordError("transcription ended without a terminal event")
	}
	if !status.DownstreamStarted && actual == nil {
		return types.NewOpenAIError(errors.New("transcription ended without data"), types.ErrorCodeBadResponse, http.StatusBadGateway, types.ErrOptionWithSkipRetry()), nil
	}
	if !finished && !reported && status.DownstreamStarted && c.Request.Context().Err() == nil {
		if err := helper.StringData(c, `{"type":"error","code":"transcription_interrupted","message":"Transcription ended before completion"}`); err != nil {
			status.RecordError("transcription error write failed")
		}
	}
	if actual != nil {
		return nil, actual
	}
	if failed || !status.DownstreamStarted {
		return nil, &dto.Usage{}
	}
	prompt := info.GetEstimatePromptTokens()
	return nil, &dto.Usage{PromptTokens: prompt, TotalTokens: prompt}
}
