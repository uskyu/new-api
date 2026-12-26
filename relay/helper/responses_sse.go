package helper

import (
	"errors"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Only Responses has JSON documents here. Keep supporting services with no
// blank lines between complete documents. Never forward a partial JSON line.
type responsesSSE struct {
	pending strings.Builder
	event   string
}

func (s *responsesSSE) line(line string) (string, error) {
	if line == "" {
		if s.pending.Len() == 0 {
			s.event = ""
			return "", nil
		}
		data := s.pending.String()
		s.pending.Reset()
		if !gjson.Valid(data) {
			return "", errors.New("invalid Responses SSE document")
		}
		return s.document(data)
	}
	if name, ok := strings.CutPrefix(line, "event:"); ok {
		if len(name) > 256 {
			return "", errors.New("oversized SSE event name")
		}
		s.event = strings.TrimSpace(name)
		return "", nil
	}
	data, ok := strings.CutPrefix(line, "data:")
	if !ok {
		if strings.TrimSpace(line) == "[DONE]" {
			return "[DONE]", nil
		}
		return "", nil // id, retry, and comments are not business progress
	}
	data = strings.TrimPrefix(data, " ")
	if s.pending.Len() == 0 && strings.TrimSpace(data) == "[DONE]" {
		return "[DONE]", nil
	}
	if s.pending.Len() != 0 {
		if s.pending.Len()+1+len(data) > getScannerBufferSize() {
			return "", errors.New("Responses SSE event exceeds buffer limit")
		}
		// A newline between JSON fields is whitespace. Never emit a second
		// unprefixed SSE field, and do not accept literal newlines in strings.
		s.pending.WriteByte('\n')
		s.pending.WriteString(data)
		return "", nil // validate once at the next blank line, not once per fragment
	}
	if len(strings.TrimSpace(data)) == 0 {
		return "", nil
	}
	if !gjson.Valid(data) {
		s.pending.WriteString(data)
		return "", nil
	}
	return s.document(data)
}

func (s *responsesSSE) document(data string) (string, error) {
	data = strings.TrimSpace(data)
	if data[0] != '{' {
		return "", errors.New("expected a Responses SSE object")
	}
	if s.event != "" && !gjson.Get(data, "type").Exists() {
		var err error
		data, err = sjson.Set(data, "type", s.event)
		if err != nil {
			return "", err
		}
	}
	s.event = ""
	return strings.ReplaceAll(data, "\n", " "), nil
}
