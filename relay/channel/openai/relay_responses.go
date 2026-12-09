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

	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {

		// 检查当前数据是否包含 completed 状态和 usage 信息
		var streamResponse dto.ResponsesStreamResponse
		if err := common.UnmarshalJsonStr(data, &streamResponse); err != nil {
			logger.LogError(c, "failed to unmarshal stream response: "+err.Error())
			sr.Error(err)
			return
		}
		started = true
		data = string(normalizeResponsesPayload([]byte(data), streamResponse.Response, "response."))
		if err := helper.ResponseChunkData(c, streamResponse, data); err != nil {
			sr.Stop(err)
			return
		}
		if streamResponse.Type == "response.failed" || streamResponse.Type == "response.error" {
			responseFailed = true
		}
		switch streamResponse.Type {
		case "response.completed", "response.done", "response.incomplete", "response.failed":
			if streamResponse.Response != nil {
				if streamResponse.Response.Usage != nil {
					*usage = responsesUsageForAccounting(streamResponse.Response.Usage)
				}
				if responseTextBuilder.Len() == 0 {
					// Some upstreams only carry the generated output on the terminal event.
					responseTextBuilder.WriteString(service.ExtractOutputTextFromResponses(streamResponse.Response))
				}
				if streamResponse.Type == "response.completed" || streamResponse.Type == "response.done" {
					if streamResponse.Response.HasImageGenerationCall() {
						c.Set("image_generation_call", true)
						c.Set("image_generation_call_quality", streamResponse.Response.GetQuality())
						c.Set("image_generation_call_size", streamResponse.Response.GetSize())
					}
				}
			}
			if streamResponse.Type == "response.completed" || streamResponse.Type == "response.done" {
				sr.Done()
				return
			}
		case "response.output_text.delta", "response.function_call_arguments.delta",
			"response.reasoning_summary_text.delta", "response.reasoning_text.delta", "response.refusal.delta":
			// Every delta kind here is generated output that upstream bills as
			// output tokens, so all of them feed the missing-usage estimate.
			responseTextBuilder.WriteString(streamResponse.Delta)
		case dto.ResponsesOutputTypeItemDone:
			// 函数调用处理
			if streamResponse.Item != nil {
				switch streamResponse.Item.Type {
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

	// Emit the terminal sentinel only for streams that ended normally. Truncated
	// streams (timeout, scanner error, ping failure, client disconnect) must not
	// look like a clean completion to the client.
	if info != nil && info.StreamStatus != nil && info.StreamStatus.IsNormalEnd() && !info.StreamStatus.HasErrors() {
		helper.Done(c)
	}
	return usage, nil
}
