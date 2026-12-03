package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMeasureReferenceVideoSeconds(t *testing.T) {
	fetchSetting := system_setting.GetFetchSetting()
	oldProtection := fetchSetting.EnableSSRFProtection
	fetchSetting.EnableSSRFProtection = false
	InitHttpClient()
	t.Cleanup(func() { fetchSetting.EnableSSRFProtection = oldProtection })

	video, err := os.ReadFile("testdata/reference_1s.mp4")
	require.NoError(t, err)

	t.Run("uses container duration", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(video)
		}))
		defer server.Close()

		duration, err := MeasureReferenceVideoSeconds(context.Background(), []string{server.URL + "/reference.mp4"})
		require.NoError(t, err)
		assert.InDelta(t, 1.024, duration, 0.001)
	})

	t.Run("accepts octet stream mp4", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(video)
		}))
		defer server.Close()

		duration, err := MeasureReferenceVideoSeconds(context.Background(), []string{server.URL + "/signed-reference"})
		require.NoError(t, err)
		assert.InDelta(t, 1.024, duration, 0.001)
	})

	t.Run("rejects unreadable mp4 payload", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("not a video"))
		}))
		defer server.Close()

		_, err := MeasureReferenceVideoSeconds(context.Background(), []string{server.URL + "/reference.mp4"})
		require.Error(t, err)
	})

	t.Run("rejects oversized response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Content-Length", strconv.Itoa(maxReferenceVideoBytes+1))
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		_, err := MeasureReferenceVideoSeconds(context.Background(), []string{server.URL + "/reference.mp4"})
		require.Error(t, err)
	})

	t.Run("rejects too many references", func(t *testing.T) {
		_, err := MeasureReferenceVideoSeconds(context.Background(), make([]string, maxReferenceVideoCount+1))
		require.Error(t, err)
	})

	t.Run("sums multiple references", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(video)
		}))
		defer server.Close()

		duration, err := MeasureReferenceVideoSeconds(context.Background(), []string{
			server.URL + "/reference-a.mp4",
			server.URL + "/reference-b.mp4",
		})
		require.NoError(t, err)
		assert.InDelta(t, 2.048, duration, 0.001)
	})
}
