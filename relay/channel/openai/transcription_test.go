package openai

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type transcriptionFlushWriter struct {
	gin.ResponseWriter
	once  sync.Once
	first chan string
	rec   *httptest.ResponseRecorder
}

func (w *transcriptionFlushWriter) Flush() {
	w.ResponseWriter.Flush()
	if w.rec.Body.Len() > 0 {
		w.once.Do(func() { w.first <- w.rec.Body.String() })
	}
}

func TestTranscriptionStreamAndUsage(t *testing.T) {
	c, resp, info, rec := responsesStreamFixture(t, "")
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	require.NoError(t, form.WriteField("model", "test-stt"))
	require.NoError(t, form.WriteField("stream", "true"))
	file, err := form.CreateFormFile("file", "input.MP3")
	require.NoError(t, err)
	frame := make([]byte, 417)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0x64})
	_, err = file.Write(frame)
	require.NoError(t, err)
	require.NoError(t, form.Close())
	c.Request = httptest.NewRequest("POST", "/v1/audio/transcriptions", &body)
	c.Request.Header.Set("Content-Type", form.FormDataContentType())
	defer common.CleanupBodyStorage(c)
	parsed, err := helper.GetAndValidateRequest(c, types.RelayFormatOpenAIAudio)
	require.NoError(t, err)
	info.IsStream = parsed.IsStream(c)
	require.True(t, info.IsStream)
	info.RelayFormat = types.RelayFormatOpenAIAudio
	first := make(chan string, 1)
	c.Writer = &transcriptionFlushWriter{ResponseWriter: c.Writer, rec: rec, first: first}
	reader, writer := io.Pipe()
	defer writer.Close()
	resp.Body = reader
	resp.Header = http.Header{"Content-Type": {"text/event-stream; charset=utf-8"}}
	done := make(chan struct{})
	var apiErr *types.NewAPIError
	var usage *dto.Usage
	go func() { defer close(done); apiErr, usage = OpenaiSTTHandler(c, resp, info, "json") }()
	_, err = io.WriteString(writer, "data: {\"type\":\"transcript.text.delta\",\"delta\":\"first\"}\n\n")
	require.NoError(t, err)
	select {
	case data := <-first:
		require.Contains(t, data, "first")
	case <-time.After(2 * time.Second):
		t.Fatal("first delta was buffered")
	}
	t.Log("first delta flushed before the terminal event")
	_, err = io.WriteString(writer, `data: {"type":"transcript.text.done","text":"first","usage":{"input_tokens":12,"output_tokens":2,"total_tokens":14,"input_token_details":{"audio_tokens":12}}}`+"\n\n")
	require.NoError(t, err)
	writer.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("transcription did not finish")
	}
	require.Nil(t, apiErr)
	require.Equal(t, 14, usage.TotalTokens)
	require.Equal(t, 12, usage.PromptTokensDetails.AudioTokens)
	require.Equal(t, 2, usage.CompletionTokenDetails.TextTokens)
	require.Equal(t, 1, strings.Count(rec.Body.String(), "transcript.text.done"))
}

func TestTranscriptionInterrupted(t *testing.T) {
	c, resp, info, rec := responsesStreamFixture(t, `data: {"type":"transcript.text.delta","delta":"partial"}`+"\n\n")
	resp.Header = http.Header{"Content-Type": {"text/event-stream"}}
	apiErr, usage := OpenaiSTTHandler(c, resp, info, "json")
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	require.Contains(t, rec.Body.String(), "transcription_interrupted")
	require.NotContains(t, rec.Body.String(), "[DONE]")
	require.True(t, info.StreamStatus.HasErrors())
}

func TestTranscriptionStreamJSONFallback(t *testing.T) {
	const body = `{"text":"ok","usage":{"input_tokens":11,"output_tokens":5,"total_tokens":16}}`
	c, resp, info, rec := responsesStreamFixture(t, body)
	resp.Header = http.Header{"Content-Type": {"application/json"}}
	apiErr, usage := OpenaiSTTHandler(c, resp, info, "json")
	require.Nil(t, apiErr)
	require.Equal(t, body, rec.Body.String())
	require.Equal(t, 11, usage.PromptTokens)
	require.Equal(t, 5, usage.CompletionTokens)
}
