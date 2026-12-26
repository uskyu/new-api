package openai

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func responsesUsageForAccounting(source *dto.Usage) dto.Usage {
	if source == nil {
		return dto.Usage{}
	}
	usage := *source
	if source.InputTokensDetails != nil {
		details := *source.InputTokensDetails
		usage.InputTokensDetails = &details
	}
	if source.OutputTokensDetails != nil {
		details := *source.OutputTokensDetails
		usage.OutputTokensDetails = &details
	}
	usage.NormalizeResponsesUsage()
	return usage
}

func normalizeResponsesPayload(data []byte, response *dto.OpenAIResponsesResponse, prefix string) []byte {
	if response == nil {
		return data
	}
	normalized := data
	createdAtPath := prefix + "created_at"
	if gjson.GetBytes(normalized, createdAtPath).Exists() {
		if updated, err := sjson.SetBytes(normalized, createdAtPath, int64(response.CreatedAt)); err == nil {
			normalized = updated
		}
	}
	if response.Usage == nil {
		return normalized
	}
	reasoningTokens := response.Usage.ResponsesReasoningTokens()
	if reasoningTokens == 0 {
		return normalized
	}
	reasoningPath := prefix + "usage.output_tokens_details.reasoning_tokens"
	if updated, err := sjson.SetBytes(normalized, reasoningPath, reasoningTokens); err == nil {
		normalized = updated
	}
	return normalized
}

func OaiResponsesHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	// read response body
	var responsesResponse dto.OpenAIResponsesResponse
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}
	err = common.Unmarshal(responseBody, &responsesResponse)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if oaiError := responsesResponse.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return nil, types.WithOpenAIError(*oaiError, resp.StatusCode)
	}

	if responsesResponse.HasImageGenerationCall() {
		c.Set("image_generation_call", true)
		c.Set("image_generation_call_quality", responsesResponse.GetQuality())
		c.Set("image_generation_call_size", responsesResponse.GetSize())
	}

	usage := responsesUsageForAccounting(responsesResponse.Usage)
	responseBody = normalizeResponsesPayload(responseBody, &responsesResponse, "")
	service.IOCopyBytesGracefully(c, resp, responseBody)
	if info == nil || info.ResponsesUsageInfo == nil || info.ResponsesUsageInfo.BuiltInTools == nil {
		return &usage, nil
	}
	// 解析 Tools 用量
	for _, tool := range responsesResponse.Tools {
		buildToolinfo, ok := info.ResponsesUsageInfo.BuiltInTools[common.Interface2String(tool["type"])]
		if !ok || buildToolinfo == nil {
			logger.LogError(c, fmt.Sprintf("BuiltInTools not found for tool type: %v", tool["type"]))
			continue
		}
		buildToolinfo.CallCount++
	}
	return &usage, nil
}

func OaiResponsesStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		logger.LogError(c, "invalid response or response body")
		return nil, types.NewError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse)
	}

	defer service.CloseResponseBodyGracefully(resp)

	var usage = &dto.Usage{}
	var responseTextBuilder strings.Builder
	var started bool
	var responseFailed bool

	var responseID string
	helper.StreamScannerHandlerWithOptions(c, resp, info, helper.StreamScannerOptions{Responses: true}, func(data string, sr *helper.StreamResult) {
		event, err := decodeResponsesEvent(data, true)
		if err != nil {
			sr.Stop(err)
			return
		}
		progress := info.StreamStatus.Responses
		progress.Observe(event.Type, len(data))
		started = true
		outcome := event.TerminalStatus()
		responseFailed = outcome == "failed" || outcome == "cancelled"
		if event.Response != nil {
			if responseID == "" {
				responseID = event.Response.ID
			}
			// Usage belongs to the upstream result, even if the client's last
			// write fails or a later terminal frame omits the counters.
			if event.Response.Usage != nil {
				*usage = responsesUsageForAccounting(event.Response.Usage)
			}
		}
		if outcome == "failed" && event.Type != "response.failed" {
			failure := responsesStreamError(data, outcome).ToOpenAIError()
			err = helper.ResponsesFailure(c, responseID, fmt.Sprint(failure.Code), failure.Message)
		} else {
			// Codex expects response.completed rather than the older done
			// alias. Translate only a verified protocol terminal, never EOF.
			if outcome != "" && event.Type != "response."+outcome {
				event.Type = "response." + outcome
				data, err = sjson.Set(data, "type", event.Type)
				if err != nil {
					sr.Stop(err)
					return
				}
			}
			data = string(normalizeResponsesPayload([]byte(data), event.Response, "response."))
			err = helper.ResponseChunkData(c, *event, data)
		}
		if err != nil {
			progress.WriteFailed = true
			sr.Stop(err)
			return
		}
		if outcome != "" {
			progress.Outcome = outcome
			if event.Response != nil {
				if responseTextBuilder.Len() == 0 {
					responseTextBuilder.WriteString(service.ExtractOutputTextFromResponses(event.Response))
				}
				if outcome == "completed" && event.Response.HasImageGenerationCall() {
					c.Set("image_generation_call", true)
					c.Set("image_generation_call_quality", event.Response.GetQuality())
					c.Set("image_generation_call_size", event.Response.GetSize())
				}
			}
			sr.Done()
			return
		}
		switch event.Type {
		case "response.output_text.delta", "response.function_call_arguments.delta",
			"response.reasoning_summary_text.delta", "response.reasoning_text.delta", "response.refusal.delta":
			// Every delta kind here is generated output that upstream bills as
			// output tokens, so all of them feed the missing-usage estimate.
			responseTextBuilder.WriteString(event.Delta)
		case dto.ResponsesOutputTypeItemDone:
			// 函数调用处理
			if event.Item != nil {
				switch event.Item.Type {
				case dto.BuildInCallWebSearchCall:
					if info != nil && info.ResponsesUsageInfo != nil && info.ResponsesUsageInfo.BuiltInTools != nil {
						if webSearchTool, exists := info.ResponsesUsageInfo.BuiltInTools[dto.BuildInToolWebSearchPreview]; exists && webSearchTool != nil {
							webSearchTool.CallCount++
						}
					}
				}
			}
		}
	})

	if usage.CompletionTokens == 0 {
		// 计算输出文本的 token 数量
		tempStr := responseTextBuilder.String()
		if len(tempStr) > 0 {
			// 非正常结束，使用输出文本的 token 数量
			completionTokens := service.CountTextToken(tempStr, info.UpstreamModelName)
			usage.CompletionTokens = completionTokens
		}
	}

	// Upstream bills the prompt as soon as it starts generating, so a stream that
	// produced any event but no usage still owes its input tokens unless the
	// upstream reported an explicit failure.
	billsPrompt := usage.CompletionTokens != 0 || (started && !responseFailed)
	if usage.PromptTokens == 0 && billsPrompt {
		usage.PromptTokens = info.GetEstimatePromptTokens()
	}

	if usage.TotalTokens == 0 {
		usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	}

	status := info.StreamStatus
	if status.IsNormalEnd() && !status.HasErrors() {
		if err := helper.StringData(c, "[DONE]"); err != nil {
			status.Responses.WriteFailed = true
			status.RecordError("could not write Responses end marker")
		}
	} else if status.Responses.Outcome == "terminal_missing" && !status.Responses.WriteFailed &&
		status.EndReason != relaycommon.StreamEndReasonClientGone && status.EndReason != relaycommon.StreamEndReasonPingFail {
		if err := helper.ResponsesFailure(c, responseID, "terminal_missing", "Stream ended before a Responses terminal event"); err != nil {
			status.Responses.WriteFailed = true
			status.RecordError("could not write Responses failure")
		}
	}
	return usage, nil
}
