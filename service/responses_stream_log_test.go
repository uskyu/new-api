package service

import (
	"testing"
	"time"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/require"
)

func TestResponsesStreamStatusLog(t *testing.T) {
	for _, tc := range []struct {
		outcome, status, direction string
		reason                     relaycommon.StreamEndReason
	}{
		{"completed", "ok", "", relaycommon.StreamEndReasonEOF},
		{"terminal_missing", "error", "upstream", relaycommon.StreamEndReasonEOF},
		{"failed", "error", "upstream", relaycommon.StreamEndReasonDone},
		{"incomplete", "error", "upstream", relaycommon.StreamEndReasonEOF},
		{"cancelled", "error", "upstream", relaycommon.StreamEndReasonDone},
		{"terminal_missing", "error", "downstream", relaycommon.StreamEndReasonClientGone},
	} {
		t.Run(tc.outcome+"/"+string(tc.reason), func(t *testing.T) {
			ss := relaycommon.NewStreamStatus()
			ss.SetEndReason(tc.reason, nil)
			ss.Responses = &relaycommon.ResponsesProgress{Outcome: tc.outcome, LastEvent: "response.output_text.delta", IdleAtEnd: 2 * time.Second, MaxGap: 4 * time.Second, DataBytes: 321, DownstreamBytes: 355, Heartbeats: 1}
			other := make(map[string]any)
			AppendStreamStatus(&relaycommon.RelayInfo{IsStream: true, StreamStatus: ss}, other)
			entry := other["stream_status"].(map[string]any)
			require.Equal(t, tc.status, entry["status"])
			require.Equal(t, tc.outcome, entry["response_status"])
			require.Equal(t, string(tc.reason), entry["end_reason"])
			if tc.direction != "" {
				require.Equal(t, tc.direction, entry["direction"])
			} else {
				require.NotContains(t, entry, "direction")
			}
			require.EqualValues(t, 2000, entry["last_event_gap_ms"])
			require.EqualValues(t, 4000, entry["max_event_gap_ms"])
			require.EqualValues(t, 321, entry["data_bytes"])
			require.Equal(t, 355, entry["sent_bytes"])
		})
	}
}
