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
			w.Header().Set("Content-Length", strconv.Itoa(maxMediaProbeBytes+1))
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

func TestMeasureTaskOutputVideoSeconds(t *testing.T) {
	fetchSetting := system_setting.GetFetchSetting()
	oldProtection := fetchSetting.EnableSSRFProtection
	fetchSetting.EnableSSRFProtection = false
	InitHttpClient()
	t.Cleanup(func() {
		fetchSetting.EnableSSRFProtection = oldProtection
		InitHttpClient()
	})

	video, err := os.ReadFile("testdata/reference_1s.mp4")
	require.NoError(t, err)

	t.Run("uses container duration and forwards headers", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "Bearer probe", r.Header.Get("Authorization"))
			assert.Equal(t, "signed", r.Header.Get("X-Probe-Token"))
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(video)
		}))
		defer server.Close()

		duration, err := MeasureTaskOutputVideoSeconds(context.Background(), server.URL+"/output", map[string]string{
			"Authorization": "Bearer probe",
			"X-Probe-Token": "signed",
		})
		require.NoError(t, err)
		assert.InDelta(t, 1.024, duration, 0.001)
	})

	t.Run("rejects a non-video payload", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		}))
		defer server.Close()

		_, err := MeasureTaskOutputVideoSeconds(context.Background(), server.URL+"/output", nil)
		require.Error(t, err)
	})

	t.Run("does not forward credentials across a redirect", func(t *testing.T) {
		cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Empty(t, r.Header.Get("Authorization"), "a redirect must not carry the channel key")
			assert.Empty(t, r.Header.Get("X-Api-Key"), "a redirect must not carry the channel key")
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(video)
		}))
		defer cdn.Close()
		source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "Bearer probe", r.Header.Get("Authorization"))
			http.Redirect(w, r, cdn.URL+"/output.mp4", http.StatusFound)
		}))
		defer source.Close()

		duration, err := MeasureTaskOutputVideoSeconds(context.Background(), source.URL+"/output", map[string]string{
			"Authorization": "Bearer probe",
			"X-Api-Key":     "channel-key",
		})
		require.NoError(t, err)
		assert.InDelta(t, 1.024, duration, 0.001)
	})
}
