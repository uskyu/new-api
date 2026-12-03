package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const (
	referenceVideoProbeTimeout      = 30 * time.Second
	referenceVideoMeasurementBudget = 60 * time.Second
	maxReferenceVideoCount          = 10
	maxReferenceVideoBytes          = 100 << 20
)

// MeasureReferenceVideoSeconds downloads each user-supplied reference video
// through the SSRF-protected client and returns the sum of its container
// duration. The caller must reject the task when this cannot be measured; a
// request-side duration must never silently become a billing measurement.
func MeasureReferenceVideoSeconds(ctx context.Context, rawURLs []string) (float64, error) {
	if len(rawURLs) == 0 {
		return 0, fmt.Errorf("no reference video URL to measure")
	}
	if len(rawURLs) > maxReferenceVideoCount {
		return 0, fmt.Errorf("too many reference videos to measure")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	maxBytes := int64(maxReferenceVideoBytes)
	measureCtx, cancelMeasure := context.WithTimeout(ctx, referenceVideoMeasurementBudget)
	defer cancelMeasure()

	client := GetSSRFProtectedHTTPClient()
	if client == nil {
		return 0, fmt.Errorf("reference video download client is unavailable")
	}

	var total float64
	for _, raw := range rawURLs {
		raw = strings.TrimSpace(raw)
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Host == "" {
			return 0, fmt.Errorf("reference video URL is not an HTTP URL")
		}

		probeCtx, cancel := context.WithTimeout(measureCtx, referenceVideoProbeTimeout)
		req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, raw, nil)
		if err != nil {
			cancel()
			return 0, fmt.Errorf("reference video request is invalid")
		}
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			return 0, fmt.Errorf("reference video download failed")
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			cancel()
			return 0, fmt.Errorf("reference video returned HTTP %d", resp.StatusCode)
		}
		if resp.ContentLength > maxBytes {
			resp.Body.Close()
			cancel()
			return 0, fmt.Errorf("reference video exceeds the download limit")
		}

		contentType := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
		if parsedType, _, parseErr := mime.ParseMediaType(contentType); parseErr == nil {
			contentType = parsedType
		}
		ext := strings.ToLower(path.Ext(parsed.Path))
		mp4ContentType := contentType == "" || contentType == "video/mp4" ||
			contentType == "application/octet-stream" || contentType == "binary/octet-stream"
		if !mp4ContentType && ext != ".mp4" && ext != ".m4v" {
			resp.Body.Close()
			cancel()
			return 0, fmt.Errorf("reference video must be MP4")
		}

		body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
		resp.Body.Close()
		cancel()
		if err != nil {
			return 0, fmt.Errorf("reference video read failed")
		}
		if int64(len(body)) > maxBytes {
			return 0, fmt.Errorf("reference video exceeds the download limit")
		}
		duration, err := common.GetAudioDuration(measureCtx, bytes.NewReader(body), ".mp4")
		if err != nil || math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 {
			return 0, fmt.Errorf("reference video duration is unavailable")
		}
		total += duration
	}
	return total, nil
}
