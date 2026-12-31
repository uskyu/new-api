package service

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type audioTestSettlement struct {
	relaycommon.BillingSettler
	charges []int
}

func (s *audioTestSettlement) GetPreConsumedQuota() int { return 20000 }
func (s *audioTestSettlement) Settle(quota int) error {
	s.charges = append(s.charges, quota)
	return nil
}

func TestAudioPerRequestSettlement(t *testing.T) {
	prev := common.QuotaPerUnit
	common.QuotaPerUnit = 500000
	t.Cleanup(func() { common.QuotaPerUnit = prev })
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
	for _, tokens := range []int{17, 0} {
		s := &audioTestSettlement{}
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 778889}, UserId: 778888, UserQuota: 1000000000, OriginModelName: "test-audio", StartTime: time.Now(), Billing: s}
		info.FirstResponseTime = info.StartTime
		info.FinalPreConsumedQuota = 20000
		info.PriceData.UsePrice = true
		info.PriceData.ModelPrice = 0.02
		info.PriceData.GroupRatioInfo.GroupRatio = 0.75
		usage := &dto.Usage{CompletionTokens: tokens, TotalTokens: tokens}
		usage.CompletionTokenDetails.AudioTokens = tokens
		PostAudioConsumeQuota(c, info, usage, "")
		want := 7500
		if tokens == 0 {
			want = 0
		}
		require.Equal(t, []int{want}, s.charges)
		t.Logf("audio_tokens=%d, pre=20000, settled=%v", tokens, s.charges)
	}
}

func TestAudioMediaInputClassification(t *testing.T) {
	data, err := loadFromBase64(" data:audio/wav;base64, -_8 ", "")
	require.NoError(t, err)
	payload, err := data.GetBase64Data()
	require.NoError(t, err)
	require.Equal(t, "+/8=", payload)
	_, err = loadFromBase64("!not_valid", "")
	require.Error(t, err)
	for _, code := range []types.ErrorCode{types.ErrorCodeCountTokenFailed, types.ErrorCodeConvertRequestFailed} {
		client := types.NewError(fmt.Errorf("decode: %w", err), code)
		require.True(t, types.IsSkipRetryError(client))
		require.Equal(t, 400, client.StatusCode)
		require.Equal(t, 500, types.NewError(errors.New("disk failure"), code).StatusCode)
	}
	pcm := &types.FileMeta{FileType: types.FileTypeAudio, MimeType: "audio/pcm", AudioSampleRate: 12000, Source: types.NewBase64FileSource(strings.Repeat("AAAA", 8000), "audio/pcm")}
	require.Equal(t, 17, estimateInlineAudioTokens(pcm))
	require.Equal(t, 256, estimateInlineAudioTokens(&types.FileMeta{FileType: types.FileTypeAudio}))
}
