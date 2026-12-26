package common

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

type StreamEndReason string

const (
	StreamEndReasonNone        StreamEndReason = ""
	StreamEndReasonDone        StreamEndReason = "done"
	StreamEndReasonTimeout     StreamEndReason = "timeout"
	StreamEndReasonClientGone  StreamEndReason = "client_gone"
	StreamEndReasonScannerErr  StreamEndReason = "scanner_error"
	StreamEndReasonHandlerStop StreamEndReason = "handler_stop"
	StreamEndReasonEOF         StreamEndReason = "eof"
	StreamEndReasonPanic       StreamEndReason = "panic"
	StreamEndReasonPingFail    StreamEndReason = "ping_fail"
)

const maxStreamErrorEntries = 20

type StreamErrorEntry struct {
	Message   string
	Timestamp time.Time
}

// ResponsesProgress is updated by the serialized event handler and read after
// the scanner has joined. EndReason describes transport, not protocol success.
type ResponsesProgress struct {
	Outcome         string
	LastEvent       string
	LastEventAt     time.Time
	MaxGap          time.Duration
	DataBytes       int64
	DownstreamBytes int
	IdleAtEnd       time.Duration
	WriteFailed     bool
	Heartbeats      int
}

func (p *ResponsesProgress) Observe(event string, size int) {
	now := time.Now()
	p.MaxGap = max(p.MaxGap, now.Sub(p.LastEventAt))
	p.LastEventAt = now
	p.LastEvent = event
	p.DataBytes += int64(size)
}

type StreamStatus struct {
	Responses         *ResponsesProgress
	DownstreamStarted bool // business data only; not headers or heartbeats
	EndReason         StreamEndReason
	EndError          error
	endOnce           sync.Once

	mu         sync.Mutex
	Errors     []StreamErrorEntry
	ErrorCount int
}

func NewStreamStatus() *StreamStatus {
	return &StreamStatus{}
}

func (s *StreamStatus) SetEndReason(reason StreamEndReason, err error) {
	if s == nil {
		return
	}
	s.endOnce.Do(func() {
		s.EndReason = reason
		s.EndError = err
	})
}

func (s *StreamStatus) RecordError(msg string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ErrorCount++
	if len(s.Errors) < maxStreamErrorEntries {
		s.Errors = append(s.Errors, StreamErrorEntry{
			Message:   msg,
			Timestamp: time.Now(),
		})
	}
}

func (s *StreamStatus) HasErrors() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ErrorCount > 0
}

func (s *StreamStatus) TotalErrorCount() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ErrorCount
}

func (s *StreamStatus) IsNormalEnd() bool {
	if s == nil {
		return true
	}
	if s.Responses != nil && (s.Responses.Outcome != "completed" || s.Responses.WriteFailed) {
		return false
	}
	return s.EndReason == StreamEndReasonDone ||
		s.EndReason == StreamEndReasonEOF ||
		s.EndReason == StreamEndReasonHandlerStop
}

func (s *StreamStatus) Summary() string {
	if s == nil {
		return "StreamStatus<nil>"
	}
	b := &strings.Builder{}
	fmt.Fprintf(b, "reason=%s", s.EndReason)
	if p := s.Responses; p != nil {
		fmt.Fprintf(b, " outcome=%s last_event=%s last_gap_ms=%d data_bytes=%d sent_bytes=%d pings=%d", p.Outcome, p.LastEvent, p.IdleAtEnd.Milliseconds(), p.DataBytes, p.DownstreamBytes, p.Heartbeats)
	}
	if s.EndError != nil {
		fmt.Fprintf(b, " end_error=%q", s.EndError.Error())
	}
	s.mu.Lock()
	if s.ErrorCount > 0 {
		fmt.Fprintf(b, " soft_errors=%d", s.ErrorCount)
	}
	s.mu.Unlock()
	return b.String()
}
