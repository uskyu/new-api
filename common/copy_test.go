package common

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

type rawMessageHolder struct {
	Payload json.RawMessage `json:"payload"`
	Note    string          `json:"note"`
}

func TestDeepCopyRawMessageUsesIndependentStorage(t *testing.T) {
	src := &rawMessageHolder{
		Payload: json.RawMessage(`{"input":"` + string(make([]byte, 0)) + `large payload"}`),
		Note:    "original",
	}

	dst, err := DeepCopy(src)
	require.NoError(t, err)
	require.Equal(t, src.Note, dst.Note)
	require.Equal(t, src.Payload, dst.Payload)

	dst.Payload[0] = '['
	require.JSONEq(t, `{"input":"large payload"}`, string(src.Payload))
}

func TestDeepCopyNilRawMessageStaysNil(t *testing.T) {
	src := &rawMessageHolder{Note: "only note"}
	dst, err := DeepCopy(src)
	require.NoError(t, err)
	require.Nil(t, dst.Payload)
	require.Equal(t, src.Note, dst.Note)
}
