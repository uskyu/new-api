package service

import (
	"encoding/base64"
	"encoding/binary"
	"math"
	"strings"

	"github.com/QuantumNous/new-api/types"
)

// Estimates are for reservation and missing-usage recovery only. Keep the
// existing per-file estimate for opaque IDs and unknown container durations.
func estimateInlineAudioTokens(file *types.FileMeta) int {
	const fallback = 256
	if file.Source == nil || file.Source.IsURL() {
		return fallback
	}
	s := strings.TrimSpace(file.Source.Base64Data)
	if strings.HasPrefix(s, "data:") {
		_, s, _ = strings.Cut(s, ",")
	}
	n := base64.RawStdEncoding.DecodedLen(len(strings.TrimRight(s, "=")))
	var seconds float64
	switch file.MimeType {
	case "audio/pcm":
		if file.AudioSampleRate >= 8000 && file.AudioSampleRate <= 48000 {
			seconds = float64(n) / (2 * float64(file.AudioSampleRate))
		}
	case "audio/wav", "audio/x-wav":
		// Only use the standard PCM header. Do not decode a large audio file
		// or trust a size from the header when calculating the pre-charge.
		if len(s) >= 60 {
			var header [45]byte
			if _, err := base64.StdEncoding.Decode(header[:], []byte(s[:60])); err == nil && string(header[:4]) == "RIFF" && string(header[8:16]) == "WAVEfmt " && string(header[36:40]) == "data" {
				rate := binary.LittleEndian.Uint32(header[28:32])
				if rate > 0 {
					seconds = float64(n-44) / float64(rate)
				}
			}
		}
	}
	if seconds <= 0 || seconds > 1200 {
		return fallback
	}
	return int(math.Ceil(seconds * 1000 / 60))
}
