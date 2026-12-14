package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestParseTrustedProxies(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{
			name: "default",
			raw:  defaultTrustedProxies,
			want: []string{"127.0.0.1", "::1", "172.16.0.0/12"},
		},
		{
			name: "explicit list with whitespace and empty entries",
			raw:  " 10.0.0.1 , , 172.20.0.1 ",
			want: []string{"10.0.0.1", "172.20.0.1"},
		},
		{
			name: "disabled",
			raw:  "",
			want: nil,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			require.Equal(t, testCase.want, parseTrustedProxies(testCase.raw))
		})
	}
}

func TestDefaultTrustedProxiesResolveDockerForwardedClientIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	require.NoError(t, router.SetTrustedProxies(parseTrustedProxies(defaultTrustedProxies)))
	router.GET("/client-ip", func(c *gin.Context) {
		c.String(http.StatusOK, c.ClientIP())
	})

	request := func(remoteAddr string, forwardedFor string) string {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/client-ip", nil)
		req.RemoteAddr = remoteAddr
		if forwardedFor != "" {
			req.Header.Set("X-Forwarded-For", forwardedFor)
		}
		router.ServeHTTP(recorder, req)
		require.Equal(t, http.StatusOK, recorder.Code)
		return recorder.Body.String()
	}

	for _, gateway := range []string{
		"172.20.0.1:12345",   // Docker Compose bridge gateway
		"172.29.240.1:12345", // second Docker network gateway
		"127.0.0.1:12345",    // host-local reverse proxy
	} {
		require.Equal(t, "203.0.113.7", request(gateway, "203.0.113.7"))
	}

	// A client reaching the service directly must not be able to spoof its
	// address through X-Forwarded-For.
	require.Equal(t, "198.51.100.10", request("198.51.100.10:12345", "203.0.113.7"))
}
