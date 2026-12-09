package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGlobalAPIRateLimitSeparatesSupportPolling(t *testing.T) {
	previousEnable := common.GlobalApiRateLimitEnable
	previousNum := common.GlobalApiRateLimitNum
	previousDuration := common.GlobalApiRateLimitDuration
	previousRedisEnabled := common.RedisEnabled
	common.GlobalApiRateLimitEnable = true
	common.GlobalApiRateLimitNum = 2
	common.GlobalApiRateLimitDuration = 180
	common.RedisEnabled = false
	t.Cleanup(func() {
		common.GlobalApiRateLimitEnable = previousEnable
		common.GlobalApiRateLimitNum = previousNum
		common.GlobalApiRateLimitDuration = previousDuration
		common.RedisEnabled = previousRedisEnabled
	})

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(GlobalAPIRateLimit())
	router.GET("/api/status", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/api/support/admin/unread", func(c *gin.Context) { c.Status(http.StatusOK) })

	doRequest := func(path string, remoteAddr string) int {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.RemoteAddr = remoteAddr
		router.ServeHTTP(recorder, request)
		return recorder.Code
	}

	const generalIP = "10.10.10.1:1234"
	if code := doRequest("/api/status", generalIP); code != http.StatusOK {
		t.Fatalf("first general request status = %d", code)
	}
	if code := doRequest("/api/status", generalIP); code != http.StatusOK {
		t.Fatalf("second general request status = %d", code)
	}
	if code := doRequest("/api/status", generalIP); code != http.StatusTooManyRequests {
		t.Fatalf("third general request status = %d, want 429", code)
	}

	const supportIP = "10.10.10.2:1234"
	for i := 0; i < 5; i++ {
		if code := doRequest("/api/support/admin/unread", supportIP); code != http.StatusOK {
			t.Fatalf("support request %d status = %d, want 200", i+1, code)
		}
	}

	// 客服轮询不应消耗普通 API 的额度，也不应被普通限流拦截。
	if code := doRequest("/api/status", supportIP); code != http.StatusOK {
		t.Fatalf("general request after support polling status = %d, want 200", code)
	}
}

func TestAbortRateLimitIfClientCanceled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	canceledContext := func() context.Context {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return ctx
	}
	expiredContext := func() context.Context {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		cancel()
		return ctx
	}

	for _, testCase := range []struct {
		name       string
		requestCtx context.Context
		err        error
		wantAbort  bool
	}{
		{name: "client canceled", requestCtx: canceledContext(), err: context.Canceled, wantAbort: true},
		{name: "deadline exceeded", requestCtx: expiredContext(), err: context.DeadlineExceeded, wantAbort: false},
		{name: "redis failure while client canceled", requestCtx: canceledContext(), err: errors.New("redis down"), wantAbort: false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequestWithContext(testCase.requestCtx, http.MethodGet, "/", nil)

			require.Equal(t, testCase.wantAbort, abortRateLimitIfClientCanceled(ctx, testCase.err))
			if testCase.wantAbort {
				require.Equal(t, statusClientClosedRequest, recorder.Code)
				require.True(t, ctx.IsAborted())
			}
		})
	}
}
