package openai

import (
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/service/openaicompat"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
)

func OaiResponsesToChatHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	defer service.CloseResponseBodyGracefully(resp)

	var responsesResp dto.OpenAIResponsesResponse
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}

	if err := common.Unmarshal(body, &responsesResp); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	if apiErr := responsesJSONError(&responsesResp); apiErr != nil {
		return nil, apiErr
	}

	chatId := helper.GetResponseID(c)
	chatResp, usage, err := service.ResponsesResponseToChatCompletionsResponse(&responsesResp, chatId)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	if usage == nil || usage.TotalTokens == 0 {
		text := service.ExtractOutputTextFromResponses(&responsesResp)
		usage = service.ResponseText2Usage(c, text, info.UpstreamModelName, info.GetEstimatePromptTokens())
		chatResp.Usage = *usage
	}

	var responseBody []byte
	switch info.RelayFormat {
	case types.RelayFormatClaude:
		claudeResp := service.ResponseOpenAI2Claude(chatResp, info)
		responseBody, err = common.Marshal(claudeResp)
	case types.RelayFormatGemini:
		geminiResp := service.ResponseOpenAI2Gemini(chatResp, info)
		responseBody, err = common.Marshal(geminiResp)
	default:
		responseBody, err = common.Marshal(chatResp)
	}
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
	}

	service.IOCopyBytesGracefully(c, resp, responseBody)
	return usage, nil
}

func OaiResponsesToChatStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	defer service.CloseResponseBodyGracefully(resp)

	responseId := helper.GetResponseID(c)
	createAt := time.Now().Unix()
	state := openaicompat.NewResponsesToChatStreamState(info.UpstreamModelName, false)
	state.ID = responseId
	state.Created = createAt

	var streamErr *types.NewAPIError

	if info.RelayFormat == types.RelayFormatClaude && info.ClaudeConvertInfo == nil {
		info.ClaudeConvertInfo = &relaycommon.ClaudeConvertInfo{LastMessagesType: relaycommon.LastMessageTypeNone}
	}

	sendChatChunk := func(chunk dto.ChatCompletionsStreamResponse) bool {
		if len(chunk.Choices) == 0 && chunk.Usage == nil {
			return true
		}
		if info.RelayFormat == types.RelayFormatOpenAI {
			if err := helper.ObjectData(c, &chunk); err != nil {
				streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
				return false
			}
			return true
		}

		chunkData, err := common.Marshal(&chunk)
		if err != nil {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
			return false
		}
		if err := HandleStreamFormat(c, info, string(chunkData), false, false); err != nil {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
			return false
		}
		return true
	}

	helper.StreamScannerHandlerWithOptions(c, resp, info, helper.StreamScannerOptions{Responses: true}, func(data string, sr *helper.StreamResult) {
		streamResp, err := decodeResponsesEvent(data, false)
		if err != nil {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
			sr.Stop(streamErr)
			return
		}
		progress := info.StreamStatus.Responses
		progress.Observe(streamResp.Type, len(data))
		progress.Outcome = streamResp.TerminalStatus()
		if streamResp.Response != nil && streamResp.Response.Usage != nil {
			state.Usage = openaicompat.UsageFromResponsesUsage(streamResp.Response.Usage)
		}
		if progress.Outcome == "failed" || progress.Outcome == "cancelled" {
			streamErr = responsesStreamError(data, progress.Outcome)
			sr.Stop(streamErr)
			return
		}
		chunks, err := openaicompat.ResponsesStreamEventToChatChunks(streamResp, state)
		if err != nil {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
			sr.Stop(streamErr)
			return
		}
		if progress.Outcome != "" && info.RelayFormat == types.RelayFormatClaude && info.ClaudeConvertInfo != nil && state.Usage != nil {
			info.ClaudeConvertInfo.Usage = state.Usage
		}
		for _, chunk := range chunks {
			if !sendChatChunk(chunk) {
				if info.RelayFormat == types.RelayFormatClaude && info.ClaudeConvertInfo != nil && !info.ClaudeConvertInfo.Done && c.Request.Context().Err() == nil {
					progress.Outcome = "failed"
				} else {
					progress.WriteFailed = true
				}
				sr.Stop(streamErr)
				return
			}
		}
		if progress.Outcome != "" {
			sr.Done()
		}
	})

	status := info.StreamStatus
	if streamErr == nil && (status.Responses.Outcome == "terminal_missing" || status.Responses.Outcome == "" ||
		(status.Responses.Outcome == "completed" && !status.IsNormalEnd())) {
		streamErr = types.NewOpenAIError(fmt.Errorf("responses stream ended before its terminal event"), types.ErrorCodeBadResponse, http.StatusBadGateway)
	}
	if streamErr != nil {
		// A failed, cancelled or truncated tool stream must never be finalized
		// into a successful tool_calls finish. Settle already delivered output.
		usage := state.Usage
		if status.Responses.Outcome == "cancelled" || status.DownstreamStarted || status.Responses.WriteFailed {
			types.ErrOptionWithSkipRetry()(streamErr)
		}
		if usage.TotalTokens == 0 && state.UsageText() == "" {
			return nil, streamErr
		}
		if usage.TotalTokens == 0 {
			usage = service.ResponseText2Usage(c, state.UsageText(), info.UpstreamModelName, info.GetEstimatePromptTokens())
		}
		if !status.Responses.WriteFailed && c.Request.Context().Err() == nil {
			helper.StreamErrorData(c, info.RelayFormat, streamErr, info)
		}
		return usage, nil
	}

	usage := state.Usage
	if usage.TotalTokens == 0 {
		usage = service.ResponseText2Usage(c, state.UsageText(), info.UpstreamModelName, info.GetEstimatePromptTokens())
		state.Usage = usage
	}

	if info.RelayFormat == types.RelayFormatClaude && info.ClaudeConvertInfo != nil {
		info.ClaudeConvertInfo.Usage = usage
	}
	for _, chunk := range openaicompat.FinalizeResponsesToChatStream(state) {
		if !sendChatChunk(chunk) {
			return nil, streamErr
		}
	}
	if info.RelayFormat == types.RelayFormatOpenAI && info.ShouldIncludeUsage && usage != nil {
		if err := helper.ObjectData(c, helper.GenerateFinalUsageResponse(responseId, state.Created, state.Model, *usage)); err != nil {
			// The upstream has completed. A client disconnect during the last
			// usage write is not grounds for a retry or a whole-request refund.
			status.Responses.WriteFailed = true
			status.RecordError("could not write final Chat usage")
			return usage, nil
		}
	}

	if info.RelayFormat == types.RelayFormatOpenAI {
		helper.Done(c)
	}
	return usage, nil
}
