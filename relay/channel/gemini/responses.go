package gemini

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func geminiResponses(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	out := helper.NewResponsesBridge(c, info)
	var usage dto.Usage
	var text strings.Builder
	var reason string
	var calls []gjson.Result
	var failure error
	consume := func(data string) error {
		var result dto.GeminiChatResponse
		if common.UnmarshalJsonStr(data, &result) != nil || gjson.Get(data, "error").Type != gjson.Null {
			return errors.New("invalid or failed Gemini response")
		}
		if info.IsStream {
			info.StreamStatus.Responses.Observe("gemini.chunk", len(data))
		}
		if gjson.Get(data, "usageMetadata").IsObject() {
			usage = buildUsageFromGeminiMetadata(result.UsageMetadata, info.GetEstimatePromptTokens())
		}
		if len(result.Candidates) == 0 {
			if result.PromptFeedback != nil && result.PromptFeedback.BlockReason != nil {
				reason = "content_filter"
			}
			return nil
		}
		if len(result.Candidates) > 1 || reason != "" {
			return errors.New("unexpected Gemini candidates")
		}
		candidate := result.Candidates[0]
		if candidate.FinishReason != nil && *candidate.FinishReason != "FINISH_REASON_UNSPECIFIED" {
			reason = *candidate.FinishReason
		}
		parts := gjson.Get(data, "candidates.0.content.parts").Array()
		for i, p := range candidate.Content.Parts {
			switch {
			case p.FunctionCall != nil:
				if i >= len(parts) {
					return errors.New("missing Gemini function call")
				}
				calls = append(calls, parts[i].Get("functionCall"))
			case p.InlineData != nil || p.ExecutableCode != nil || p.CodeExecutionResult != nil:
				return errors.New("unsupported Gemini output for Responses")
			case p.Text != "":
				text.WriteString(p.Text)
				if err := out.Text(p.Text, p.Thought); err != nil {
					return err
				}
			}
		}
		return nil
	}
	finish := func() (*dto.Usage, *types.NewAPIError) {
		if info.IsStream && failure == nil && info.StreamStatus.EndReason != relaycommon.StreamEndReasonDone && info.StreamStatus.EndReason != relaycommon.StreamEndReasonEOF {
			failure = errors.New("interrupted Gemini stream")
		}
		if usage.TotalTokens == 0 && text.Len() > 0 {
			usage = *service.ResponseText2Usage(c, text.String(), info.UpstreamModelName, info.GetEstimatePromptTokens())
		}
		if failure == nil && reason == "STOP" {
			for _, call := range calls {
				id, args := call.Get("id").Str, call.Get("args").Raw
				if id == "" {
					id = "call_" + common.GetUUID()
				}
				if args == "" {
					args = "{}"
				}
				if failure = out.Tool(id, call.Get("name").Str, args); failure != nil {
					break
				}
			}
		}
		if failure != nil {
			return out.Fail(failure, &usage)
		}
		body, err := out.Finish(reason, usage)
		if err != nil {
			return out.Fail(err, &usage)
		}
		if !info.IsStream {
			service.IOCopyBytesGracefully(c, resp, body)
		}
		return &usage, nil
	}
	if !info.IsStream {
		defer service.CloseResponseBodyGracefully(resp)
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusBadGateway)
		}
		failure = consume(string(data))
		return finish()
	}
	var billed *dto.Usage
	var apiErr *types.NewAPIError
	helper.StreamScannerHandlerWithOptions(c, resp, info, helper.StreamScannerOptions{Responses: true, BeforeSummary: func() { billed, apiErr = finish() }}, func(data string, sr *helper.StreamResult) {
		failure = consume(data)
		if failure != nil {
			sr.Stop(failure)
		}
	})
	return billed, apiErr
}
