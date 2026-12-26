package helper

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/require"
)

func TestResponsesCommentsDoNotExtendProgressTimeout(t *testing.T) {
	pr, pw := io.Pipe()
	defer pw.Close()
	c, resp, info := setupStreamTest(t, pr)
	resp.Body = pr
	constant.StreamingTimeout = 1
	info.DisablePing = true
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(60 * time.Millisecond)
		defer ticker.Stop()
		for range 40 {
			<-ticker.C
			if _, err := fmt.Fprint(pw, ": upstream ping\n\n"); err != nil {
				return
			}
		}
		_ = pw.Close()
	}()
	started := time.Now()
	StreamScannerHandlerWithOptions(c, resp, info, StreamScannerOptions{Responses: true}, func(string, *StreamResult) {
		t.Error("heartbeat was delivered as a business event")
	})
	<-done
	require.Equal(t, relaycommon.StreamEndReasonTimeout, info.StreamStatus.EndReason)
	require.Equal(t, "terminal_missing", info.StreamStatus.Responses.Outcome)
	require.Zero(t, info.ReceivedResponseCount)
	require.False(t, info.StreamStatus.DownstreamStarted)
	require.Zero(t, info.StreamStatus.Responses.Heartbeats)
	t.Logf("comments every 60ms: deadline %v, %s", time.Since(started).Round(time.Millisecond), info.StreamStatus.Summary())
}

func TestResponsesCommentCannotHideTruncation(t *testing.T) {
	c, resp, info := setupStreamTest(t, strings.NewReader(": test\n\nid: 1\nevent: error\ndata: {\"message\":\"busy\"}\n\n"))
	StreamScannerHandlerWithOptions(c, resp, info, StreamScannerOptions{Responses: true}, func(data string, sr *StreamResult) {
		requireString := `"type":"error"`
		if !strings.Contains(data, requireString) {
			t.Errorf("missing event type in %q", data)
		}
	})
	require.Equal(t, 1, info.ReceivedResponseCount)
	require.False(t, info.StreamStatus.IsNormalEnd())
}

func TestResponsesSSEBoundedMultiline(t *testing.T) {
	prev := constant.StreamScannerMaxBufferMB
	constant.StreamScannerMaxBufferMB = 1
	t.Cleanup(func() { constant.StreamScannerMaxBufferMB = prev })
	var s responsesSSE
	_, err := s.line("data: {" + strings.Repeat(" ", 1<<19))
	require.NoError(t, err)
	_, err = s.line("data: " + strings.Repeat(" ", 1<<19) + "}")
	require.ErrorContains(t, err, "buffer limit")
}

func TestResponsesPingAndBusinessOutputAreDistinct(t *testing.T) {
	c, resp, info := setupStreamTest(t, strings.NewReader("data: {\"type\":\"response.created\"}\n\n"))
	SetEventStreamHeaders(c)
	require.NoError(t, PingData(c))
	StreamScannerHandlerWithOptions(c, resp, info, StreamScannerOptions{Responses: true}, func(data string, sr *StreamResult) { sr.Stop(fmt.Errorf("failed before output")) })
	require.False(t, info.StreamStatus.DownstreamStarted)
	require.Equal(t, http.StatusOK, c.Writer.Status())
}
