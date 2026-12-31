package helper

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/bytedance/gopkg/util/gopool"

	"github.com/gin-gonic/gin"
)

const (
	InitialScannerBufferSize    = 64 << 10 // 64KB (64*1024)
	DefaultMaxScannerBufferSize = 64 << 20 // 64MB (64*1024*1024) default SSE buffer size
	DefaultPingInterval         = 10 * time.Second
	// streamWriteTimeout bounds a write blocked on a client that stopped
	// reading so the unconditional cleanup can wait for every writer without
	// hanging forever. StreamWriteBudget adds the time a client reading at
	// streamMinClientRate needs for the data.
	streamWriteTimeout  = 30 * time.Second
	streamMinClientRate = 8 << 10 // bytes per second
)

func getScannerBufferSize() int {
	if constant.StreamScannerMaxBufferMB > 0 {
		return constant.StreamScannerMaxBufferMB << 20
	}
	return DefaultMaxScannerBufferSize
}

func NewStreamScanner(reader io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, InitialScannerBufferSize), getScannerBufferSize())
	return scanner
}

func copyCodexSSEHeaders(c *gin.Context, resp *http.Response) {
	if c == nil || c.Writer == nil || resp == nil {
		return
	}
	for _, name := range []string{"X-Reasoning-Included", "X-Codex-Turn-State"} {
		values := resp.Header.Values(name)
		if !service.ShouldCopyUpstreamHeader(c, name, values) {
			continue
		}
		for _, value := range values {
			if value != "" {
				c.Writer.Header().Add(name, value)
			}
		}
	}
}

// StreamWriteBudget gives the writes of one stream a deadline of
// streamWriteTimeout past the time a client reading at streamMinClientRate
// needs for everything written so far. A fixed deadline per write cut slow
// clients off in the middle of a multi-megabyte image event, and the timeout
// looked like a client disconnect. The budget carries over between writes
// because the kernel can still hold megabytes of earlier writes and wakes a
// blocked writer only after a large part of them drains. A client that stops
// reading is still cut off once the budget runs out. Callers serialize writes.
type StreamWriteBudget struct {
	drainBy time.Time
}

// Deadline returns the write deadline for n more bytes written at now.
func (b *StreamWriteBudget) Deadline(now time.Time, n int) time.Time {
	if b.drainBy.Before(now) {
		b.drainBy = now
	}
	b.drainBy = b.drainBy.Add(time.Duration(n) * time.Second / streamMinClientRate)
	return b.drainBy.Add(streamWriteTimeout)
}

// streamResponseWriter sets the connection write deadline from its budget
// before every write. Writers that don't support deadlines (e.g. httptest
// recorders) are silently ignored.
type streamResponseWriter struct {
	gin.ResponseWriter
	budget StreamWriteBudget
}

func (w *streamResponseWriter) Write(p []byte) (int, error) {
	_ = http.NewResponseController(w.ResponseWriter).SetWriteDeadline(w.budget.Deadline(time.Now(), len(p)))
	return w.ResponseWriter.Write(p)
}

func (w *streamResponseWriter) WriteString(s string) (int, error) {
	_ = http.NewResponseController(w.ResponseWriter).SetWriteDeadline(w.budget.Deadline(time.Now(), len(s)))
	return w.ResponseWriter.WriteString(s)
}

// Unwrap lets http.ResponseController reach the connection.
func (w *streamResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

type StreamScannerOptions struct {
	FlushHeaders           bool
	ClientGoneDrainTimeout time.Duration
	Responses              bool   // parse JSON SSE documents and track Responses protocol status
	BeforeSummary          func() // after workers join; allow converters to write the verified terminal event
}

func StreamScannerHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo, dataHandler func(data string, sr *StreamResult)) {
	StreamScannerHandlerWithOptions(c, resp, info, StreamScannerOptions{}, dataHandler)
}

func StreamScannerHandlerWithOptions(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo, options StreamScannerOptions, dataHandler func(data string, sr *StreamResult)) {
	if resp == nil || dataHandler == nil {
		return
	}

	// 无条件新建 StreamStatus
	info.StreamStatus = relaycommon.NewStreamStatus()

	ctx, cancel := context.WithCancel(context.Background())
	streamingTimeout := time.Duration(constant.StreamingTimeout) * time.Second
	if streamingTimeout <= 0 {
		streamingTimeout = 300 * time.Second
		logger.LogError(c, "invalid streaming timeout, fallback to 300s")
	}

	var (
		stopChan    = make(chan bool, 3)
		scanner     = NewStreamScanner(resp.Body)
		ticker      = time.NewTicker(streamingTimeout)
		pingTicker  *time.Ticker
		writeMutex  sync.Mutex     // Mutex to protect concurrent writes
		wg          sync.WaitGroup // 用于等待所有 goroutine 退出
		cleanupOnce sync.Once
		stopOnce    sync.Once
	)

	stop := func() {
		stopOnce.Do(func() {
			close(stopChan)
		})
	}

	generalSettings := operation_setting.GetGeneralSetting()
	pingEnabled := generalSettings.PingIntervalEnabled && !info.DisablePing
	pingInterval := time.Duration(generalSettings.PingIntervalSeconds) * time.Second
	if pingInterval <= 0 {
		pingInterval = DefaultPingInterval
	}

	if options.Responses {
		info.StreamStatus.Responses = &relaycommon.ResponsesProgress{LastEventAt: time.Now()}
		// An upstream comment is not model progress. Keep the downstream alive
		// independently, without changing global Ping for other protocols.
		idle := time.Duration(constant.ResponsesIdlePingSeconds) * time.Second
		if !info.DisablePing && idle > 0 && (!pingEnabled || idle < pingInterval) {
			pingEnabled, pingInterval = true, idle
		}
	}
	if pingEnabled {
		pingTicker = time.NewTicker(pingInterval)
	}

	if common.DebugEnabled {
		// print timeout and ping interval for debugging
		println("relay timeout seconds:", common.RelayTimeout)
		println("relay max idle conns:", common.RelayMaxIdleConns)
		println("relay max idle conns per host:", common.RelayMaxIdleConnsPerHost)
		println("streaming timeout seconds:", int64(streamingTimeout.Seconds()))
		println("ping interval seconds:", int64(pingInterval.Seconds()))
	}

	cleanup := func() {
		cleanupOnce.Do(func() {
			cancel()
			stop()
			// Closing the upstream body immediately unblocks scanner.Scan and tells
			// the provider to stop producing data after client disconnect.
			if resp.Body != nil {
				_ = resp.Body.Close()
			}
			// A handler may still have queued data and reset the idle clock.
			// Stop the timers after the final callback rather than racing Reset.
			wg.Wait()
			ticker.Stop()
			if pingTicker != nil {
				pingTicker.Stop()
			}
		})
	}
	// Do not return the Gin context to its pool while any stream goroutine can use it.
	defer cleanup()

	scanner.Split(bufio.ScanLines)
	// Finish the request keepalive before touching response headers. The
	// scanner owns subsequent ping and data writes through its shared mutex.
	if writer, ok := c.Writer.(*streamKeepAliveWriter); ok {
		writer.stop()
	}
	copyCodexSSEHeaders(c, resp)
	SetEventStreamHeaders(c)
	if options.FlushHeaders {
		if err := FlushWriter(c); err != nil {
			logger.LogError(c, "flush stream headers failed: "+err.Error())
			if !requestContextDone(c) {
				info.StreamStatus.RecordError("flush stream headers failed: " + err.Error())
			}
		}
	}

	lastWrite := time.Now() // guarded by writeMutex; do not interleave event and ping
	initialSize := max(0, c.Writer.Size())
	ctx = context.WithValue(ctx, "stop_chan", stopChan)

	// Handle ping data sending with improved error handling
	if pingEnabled && pingTicker != nil {
		wg.Add(1)
		gopool.Go(func() {
			defer func() {
				if r := recover(); r != nil {
					logger.LogError(c, fmt.Sprintf("ping goroutine panic: %v", r))
					info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPanic, fmt.Errorf("ping panic: %v", r))
					stop()
				}
				if common.DebugEnabled {
					println("ping goroutine exited")
				}
				wg.Done()
			}()

			// Responses already have a business-progress timeout, including
			// streams that contain only heartbeat comments.
			var maxPing <-chan time.Time
			if !options.Responses {
				pingTimeout := time.NewTimer(30 * time.Minute)
				defer pingTimeout.Stop()
				maxPing = pingTimeout.C
			}

			for {
				select {
				case <-pingTicker.C:
					var err error
					func() {
						writeMutex.Lock()
						defer writeMutex.Unlock()
						if ctx.Err() != nil || requestContextDone(c) {
							return
						}
						if options.Responses && time.Since(lastWrite) < pingInterval {
							pingTicker.Reset(max(time.Millisecond, pingInterval-time.Since(lastWrite)))
							return
						}
						err = PingData(c)
						if err == nil && options.Responses {
							info.StreamStatus.Responses.Heartbeats++
							lastWrite = time.Now()
							pingTicker.Reset(pingInterval)
						}
					}()
					if ctx.Err() != nil || requestContextDone(c) {
						return
					}
					if err != nil {
						logger.LogError(c, "ping data error: "+err.Error())
						info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPingFail, err)
						stop()
						return
					}
					if common.DebugEnabled {
						println("ping data sent")
					}
				case <-ctx.Done():
					return
				case <-stopChan:
					return
				case <-c.Request.Context().Done():
					// 监听客户端断开连接
					return
				case <-maxPing:
					logger.LogError(c, "ping goroutine max duration reached")
					return
				}
			}
		})
	}

	dataChan := make(chan string, 10)

	wg.Add(1)
	gopool.Go(func() {
		defer func() {
			if r := recover(); r != nil {
				logger.LogError(c, fmt.Sprintf("data handler goroutine panic: %v", r))
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPanic, fmt.Errorf("handler panic: %v", r))
			}
			stop()
			wg.Done()
		}()
		sr := newStreamResult(info.StreamStatus)
		for data := range dataChan {
			if requestContextDone(c) && options.ClientGoneDrainTimeout <= 0 {
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, c.Request.Context().Err())
				return
			}
			sr.reset()
			func() {
				writeMutex.Lock()
				defer writeMutex.Unlock()
				if requestContextDone(c) && options.ClientGoneDrainTimeout <= 0 {
					info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, c.Request.Context().Err())
					return
				}
				before := max(0, c.Writer.Size())
				dataHandler(data, sr)
				if c.Writer.Size() > before {
					info.StreamStatus.DownstreamStarted = true
					if options.Responses {
						lastWrite = time.Now()
						if pingTicker != nil {
							pingTicker.Reset(pingInterval)
						}
					}
				}
			}()
			if sr.IsStopped() {
				return
			}
		}
	})

	// Scanner goroutine with improved error handling
	wg.Add(1)
	common.RelayCtxGo(ctx, func() {
		defer func() {
			close(dataChan)
			if r := recover(); r != nil {
				logger.LogError(c, fmt.Sprintf("scanner goroutine panic: %v", r))
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPanic, fmt.Errorf("scanner panic: %v", r))
			}
			stop()
			if common.DebugEnabled {
				println("scanner goroutine exited")
			}
			wg.Done()
		}()

		var documents responsesSSE
		for scanner.Scan() {
			// 检查是否需要停止
			select {
			case <-stopChan:
				return
			case <-ctx.Done():
				return
			case <-c.Request.Context().Done():
				if options.ClientGoneDrainTimeout <= 0 {
					info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, c.Request.Context().Err())
					return
				}
			default:
			}

			data := scanner.Text()
			if options.Responses {
				var err error
				data, err = documents.line(data)
				if err != nil {
					info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonScannerErr, err)
					return
				}
				if data == "" {
					continue
				}
				ticker.Reset(streamingTimeout)
			} else {
				ticker.Reset(streamingTimeout)
				var hasDataPrefix bool
				data, hasDataPrefix = strings.CutPrefix(data, "data:")
				data = strings.TrimSpace(data)
				if (!hasDataPrefix && data != "[DONE]") || data == "" {
					continue
				}
			}
			if data != "[DONE]" {
				info.SetFirstResponseTime()
				info.ReceivedResponseCount++

				select {
				case dataChan <- data:
				case <-ctx.Done():
					return
				case <-stopChan:
					return
				}
			} else {
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonDone, nil)
				if common.DebugEnabled {
					println("received [DONE], stopping scanner")
				}
				return
			}
		}

		if ctx.Err() != nil {
			return // cleanup closed the body after the consumer had stopped
		}
		if options.Responses && documents.pending.Len() != 0 && scanner.Err() == nil {
			info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonScannerErr, fmt.Errorf("truncated Responses SSE document"))
			return
		}
		if err := scanner.Err(); err != nil {
			if err != io.EOF {
				logger.LogError(c, "scanner error: "+err.Error())
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonScannerErr, err)
			}
		}
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonEOF, nil)
	})

	// 主循环等待完成或超时
mainLoop:
	select {
	case <-ticker.C:
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonTimeout, nil)
	case <-stopChan:
		// EndReason already set by the goroutine that triggered stopChan
	case <-c.Request.Context().Done():
		if options.ClientGoneDrainTimeout <= 0 {
			info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, c.Request.Context().Err())
			break
		}
		logger.LogInfo(c, fmt.Sprintf("client gone, draining upstream for %.0fs", options.ClientGoneDrainTimeout.Seconds()))
		drainTimer := time.NewTimer(options.ClientGoneDrainTimeout)
		select {
		case <-stopChan:
			if !drainTimer.Stop() {
				select {
				case <-drainTimer.C:
				default:
				}
			}
			break mainLoop
		case <-ticker.C:
			info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonTimeout, nil)
			break mainLoop
		case <-drainTimer.C:
			info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, c.Request.Context().Err())
			logger.LogWarn(c, fmt.Sprintf("client gone drain timeout after %.0fs", options.ClientGoneDrainTimeout.Seconds()))
		}
	}

	cleanup()
	if options.BeforeSummary != nil {
		options.BeforeSummary()
	}
	if p := info.StreamStatus.Responses; p != nil {
		p.DownstreamBytes = max(0, c.Writer.Size()-initialSize)
		p.IdleAtEnd = time.Since(p.LastEventAt)
		p.MaxGap = max(p.MaxGap, p.IdleAtEnd)
		if p.Outcome == "" {
			p.Outcome = "terminal_missing"
		}
	}
	if info.StreamStatus.IsNormalEnd() && !info.StreamStatus.HasErrors() {
		logger.LogInfo(c, fmt.Sprintf("stream ended: %s", info.StreamStatus.Summary()))
	} else {
		logger.LogError(c, fmt.Sprintf("stream ended: %s, received=%d", info.StreamStatus.Summary(), info.ReceivedResponseCount))
	}
}
