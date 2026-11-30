package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCheckinTurnstileCheckSelectsConfiguredCaptcha(t *testing.T) {
	gin.SetMode(gin.TestMode)
	checkin := operation_setting.GetCheckinSetting()
	previousCaptchaEnabled := checkin.CaptchaEnabled
	previousTurnstileEnabled := common.TurnstileCheckEnabled
	t.Cleanup(func() {
		checkin.CaptchaEnabled = previousCaptchaEnabled
		common.TurnstileCheckEnabled = previousTurnstileEnabled
	})
	common.TurnstileCheckEnabled = true

	t.Run("self-hosted challenge bypasses Turnstile middleware", func(t *testing.T) {
		checkin.CaptchaEnabled = true
		reached := false
		router := gin.New()
		router.POST("/checkin", CheckinTurnstileCheck(), func(c *gin.Context) {
			reached = true
			c.Status(http.StatusNoContent)
		})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/checkin", nil))

		require.True(t, reached)
		require.Equal(t, http.StatusNoContent, response.Code)
	})

	t.Run("disabled self-hosted challenge preserves Turnstile gate", func(t *testing.T) {
		checkin.CaptchaEnabled = false
		reached := false
		router := gin.New()
		router.POST("/checkin", CheckinTurnstileCheck(), func(c *gin.Context) {
			reached = true
			c.Status(http.StatusNoContent)
		})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/checkin", nil))

		require.False(t, reached)
		require.True(t, response.Body.Len() > 0)
	})
}
