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
	"golang.org/x/net/http/httpguts"
)

const (
	mediaProbeTimeout               = 30 * time.Second
	referenceVideoMeasurementBudget = 60 * time.Second
	maxReferenceVideoCount          = 10
	maxMediaProbeBytes              = 100 << 20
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
	measureCtx, cancelMeasure := context.WithTimeout(ctx, referenceVideoMeasurementBudget)
	defer cancelMeasure()

	var total float64
	for _, raw := range rawURLs {
		duration, err := probeMP4Seconds(measureCtx, raw, nil, "reference video", mediaProbeTimeout)
		if err != nil {
			return 0, err
		}
		total += duration
	}
	return total, nil
}

// MeasureTaskOutputVideoSeconds measures one completed task's generated video.
// It is a diagnostic observation only: the caller must keep the measured value
// out of usage facts that price the task. The URL and headers come from the
// plugin's artifact descriptor, never from the gateway's public content URL.
// Errors are deliberately generic so a signed URL or credential cannot be
// recovered from them.
func MeasureTaskOutputVideoSeconds(ctx context.Context, rawURL string, headers map[string]string) (float64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	return probeMP4Seconds(ctx, rawURL, headers, "task output video", mediaProbeTimeout)
}

// probeMP4Seconds is the shared download and container-parse path behind the
// submission-time reference probe and the completion-time output probe. It
// validates the URL, bounds the response size and time, accepts only MP4-ish
// payloads, and rejects a missing, zero, NaN or infinite duration.
func probeMP4Seconds(ctx context.Context, rawURL string, headers map[string]string, label string, timeout time.Duration) (float64, error) {
	rawURL = strings.TrimSpace(rawURL)
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return 0, fmt.Errorf("%s URL is not an HTTP URL", label)
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, fmt.Errorf("%s request is invalid", label)
	}
	applyProbeHeaders(req.Header, headers)

	client := GetSSRFProtectedHTTPClient()
	if client == nil {
		return 0, fmt.Errorf("%s download client is unavailable", label)
	}
	if len(req.Header) > 0 {
		// Caller headers can carry an upstream credential. A redirect to a
		// different origin must not forward them to what may be a third-party
		// CDN, so the redirected request starts with no headers.
		scoped := *client
		checkRedirect := scoped.CheckRedirect
		scoped.CheckRedirect = func(next *http.Request, via []*http.Request) error {
			if checkRedirect != nil {
				if err := checkRedirect(next, via); err != nil {
					return err
				}
			}
			if len(via) > 0 {
				previous := via[len(via)-1].URL
				if previous == nil || !strings.EqualFold(previous.Scheme, next.URL.Scheme) ||
					!strings.EqualFold(previous.Host, next.URL.Host) {
					next.Header = make(http.Header)
				}
			}
			return nil
		}
		client = &scoped
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%s download failed", label)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("%s returned HTTP %d", label, resp.StatusCode)
	}
	if resp.ContentLength > maxMediaProbeBytes {
		return 0, fmt.Errorf("%s exceeds the download limit", label)
	}

	contentType := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
	if parsedType, _, parseErr := mime.ParseMediaType(contentType); parseErr == nil {
		contentType = parsedType
	}
	ext := strings.ToLower(path.Ext(parsed.Path))
	mp4ContentType := contentType == "" || contentType == "video/mp4" ||
		contentType == "application/mp4" || contentType == "application/octet-stream" ||
		contentType == "binary/octet-stream"
	if !mp4ContentType && ext != ".mp4" && ext != ".m4v" {
		return 0, fmt.Errorf("%s must be MP4", label)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxMediaProbeBytes+1))
	if err != nil {
		return 0, fmt.Errorf("%s read failed", label)
	}
	if int64(len(body)) > maxMediaProbeBytes {
		return 0, fmt.Errorf("%s exceeds the download limit", label)
	}
	duration, err := common.GetAudioDuration(probeCtx, bytes.NewReader(body), ".mp4")
	if err != nil || math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 {
		return 0, fmt.Errorf("%s duration is unavailable", label)
	}
	return duration, nil
}

// applyProbeHeaders forwards only safe caller-supplied headers. Invalid names,
// values, and transport-owned framing headers are ignored rather than causing
// a request that could fail unpredictably.
func applyProbeHeaders(target http.Header, headers map[string]string) {
	for name, value := range headers {
		name = strings.TrimSpace(name)
		if !httpguts.ValidHeaderFieldName(name) || !httpguts.ValidHeaderFieldValue(value) {
			continue
		}
		switch strings.ToLower(name) {
		case "host", "content-length", "accept-encoding", "connection", "proxy-connection",
			"keep-alive", "proxy-authorization", "te", "trailer", "transfer-encoding", "upgrade":
			continue
		}
		target.Set(http.CanonicalHeaderKey(name), value)
	}
}
