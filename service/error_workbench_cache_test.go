package service

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func TestNormalizeErrorWorkbenchTimestampsSharesRollingWindowAndPreservesNarrowRanges(t *testing.T) {
	now := common.GetTimestamp()

	start, end := normalizeErrorWorkbenchTimestamps(now-model.ErrorWorkbenchLookbackSeconds, now)
	require.Zero(t, start)
	require.Zero(t, end)

	start, end = normalizeErrorWorkbenchTimestamps(now-model.ErrorWorkbenchLookbackSeconds-60, now+60)
	require.Zero(t, start)
	require.Zero(t, end)

	narrowStart := now - 60*60
	start, end = normalizeErrorWorkbenchTimestamps(narrowStart, now)
	require.Equal(t, narrowStart, start)
	require.Zero(t, end)

	historicalStart := now - 2*60*60
	historicalEnd := now - 60*60
	start, end = normalizeErrorWorkbenchTimestamps(historicalStart, historicalEnd)
	require.Equal(t, historicalStart, start)
	require.Equal(t, historicalEnd, end)
}
