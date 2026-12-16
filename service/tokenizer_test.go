package service

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
	"github.com/tiktoken-go/tokenizer/codec"
)

func TestCountTextTokenLongUnpunctuatedRunIsLinear(t *testing.T) {
	encoder := codec.NewCl100kBase()
	text := strings.Repeat("中", 100_000)

	start := time.Now()
	got := getTokenNum(encoder, text)
	elapsed := time.Since(start)

	// Each cut adds at most a small number of tokens; the count stays within a
	// few percent of an unsplit reference on a shorter run of the same text.
	referenceText := strings.Repeat("中", 2048)
	reference := getTokenNum(encoder, referenceText)
	require.InDelta(t, float64(reference)*float64(utf8.RuneCountInString(text))/float64(utf8.RuneCountInString(referenceText)), float64(got), float64(got)*0.05)
	require.Less(t, elapsed, 5*time.Second)
}

func TestCountTextTokenPreservesOrdinaryText(t *testing.T) {
	encoder := codec.NewCl100kBase()
	text := "Hello, world! 你好，世界。\nLine two\twith tabs 12345."

	got := getTokenNum(encoder, text)
	expected, err := encoder.Count(text)
	require.NoError(t, err)
	require.Equal(t, expected, got)
}

func TestCountTextTokenSplitsOnlyLongSameClassRuns(t *testing.T) {
	encoder := codec.NewCl100kBase()

	// Short runs and numeric runs must not be split at maxRunBytes boundaries.
	short := strings.Repeat("ab", 200) + " " + strings.Repeat("9", 4000)
	got := getTokenNum(encoder, short)
	expected, err := encoder.Count(short)
	require.NoError(t, err)
	require.Equal(t, expected, got)

	// A long letter run must still return a positive count without panicking.
	long := strings.Repeat("a", 32_768)
	require.Positive(t, getTokenNum(encoder, long))
}
