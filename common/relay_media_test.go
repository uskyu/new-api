package common

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRelayMediaBase64(t *testing.T) {
	for _, payload := range []string{"+/8=", "+/8", "-_8=", " \n-_8\r\n"} {
		data, normalized, err := DecodeMediaBase64(payload)
		require.NoError(t, err)
		require.Equal(t, []byte{251, 255}, data)
		require.Equal(t, "+/8=", normalized)
	}
	for _, payload := range []string{"", "?", "A", "a==b", "a+b_", "aaaa=", "ab="} {
		_, err := NormalizeMediaBase64(payload)
		require.Error(t, err)
	}
}

func TestRelayMediaCopy(t *testing.T) {
	source := struct {
		Input  json.RawMessage
		Stream *bool
	}{[]byte(`["x"]`), GetPointer(false)}
	clone, err := DeepCopy(&source)
	require.NoError(t, err)
	require.Equal(t, source, *clone)
	clone.Input[2] = 'y'
	require.Equal(t, `["x"]`, string(source.Input))
}

func TestRelayMediaWebM(t *testing.T) {
	header := []byte{0x1a, 0x45, 0xdf, 0xa3, 0x80, 0x18, 0x53, 0x80, 0x67, 0xff}
	for _, tc := range []struct {
		body []byte
		want float64
	}{
		{[]byte{0x15, 0x49, 0xa9, 0x66, 0x8e, 0x44, 0x89, 0x84, 0x44, 0x7a, 0, 0, 0x2a, 0xd7, 0xb1, 0x83, 0x1e, 0x84, 0x80}, 2},
		{[]byte{0x1f, 0x43, 0xb6, 0x75, 0xff, 0xe7, 0x81, 0, 0xa3, 0x85, 0x81, 0, 0, 0x80, 0, 0xa3, 0x85, 0x81, 0, 20, 0x80, 0}, 0.04},
	} {
		file := append(header, tc.body...)
		d, err := GetAudioDuration(context.Background(), bytes.NewReader(file), ".webm")
		require.NoError(t, err)
		require.InDelta(t, tc.want, d, 1e-8)
		_, err = GetAudioDuration(context.Background(), bytes.NewReader(file[:len(file)-1]), ".webm")
		require.Error(t, err)
	}
}

func TestRelayMediaMP3(t *testing.T) {
	frame := make([]byte, 417)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0x64})
	duration := func(b []byte) (float64, error) {
		return GetAudioDuration(context.Background(), bytes.NewReader(b), ".MP3")
	}
	want, err := duration(frame)
	require.NoError(t, err)
	require.Positive(t, want)
	got, err := duration(append(frame, frame[:90]...))
	require.NoError(t, err)
	require.Equal(t, want, got)
	_, err = duration(frame[:90])
	require.Error(t, err)
}
