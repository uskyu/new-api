package common

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"math/bits"
)

var errWebM = errors.New("invalid or incomplete WebM timing information")

// EBML variable-length integer. IDs retain the marker bit; sizes do not.
func webmInt(r *bufio.Reader, id bool) (int64, error) {
	b, err := r.ReadByte()
	if err != nil {
		return 0, err
	}
	n := bits.LeadingZeros8(b)
	if n == 8 || (id && n >= 4) {
		return 0, errWebM
	}
	if !id {
		b &= 0x7f >> n
	}
	v := int64(b)
	for i := 0; i < n; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		v = v<<8 | int64(b)
	}
	if !id && v == 1<<(7*(n+1))-1 {
		return -1, nil
	}
	return v, nil
}

// Read Info.Duration when available. MediaRecorder often omits it and uses
// unknown-size clusters; use their last block timestamp in that case. Walk
// only timing containers, never search compressed data for byte patterns.
func webmDuration(src io.ReadSeeker) (float64, error) {
	end, err := src.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}
	if _, err = src.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	limited := &io.LimitedReader{R: src, N: end}
	r := bufio.NewReader(limited)
	pos := func() int64 { return end - limited.N - int64(r.Buffered()) }
	var duration float64
	var scale int64 = 1_000_000
	var cluster, latest, previous int64 = -1, -1, -1
	var segment, infoEnd, clusterEnd int64
	var buf [8]byte
	for count := 0; pos() < end; count++ {
		if count >= 500000 {
			return 0, errWebM
		}
		start := pos()
		id, err := webmInt(r, true)
		if err != nil {
			return 0, err
		}
		size, err := webmInt(r, false)
		if err != nil {
			return 0, err
		}
		if count == 0 && id != 0x1a45dfa3 {
			return 0, errWebM
		}
		limit := end
		if segment > 0 {
			limit = segment
		}
		if start < infoEnd {
			limit = infoEnd
		} else if start < clusterEnd {
			limit = clusterEnd
		}
		if size < 0 && (id == 0x18538067 || id == 0x1f43b675) {
			size = limit - pos()
		}
		if size < 0 || size > limit-pos() {
			return 0, errWebM
		}
		next := pos() + size
		switch id {
		case 0x18538067: // Segment
			if segment != 0 {
				return 0, errWebM
			}
			segment = next
			continue
		case 0x1549a966: // Info
			if segment == 0 {
				return 0, errWebM
			}
			infoEnd = next
			continue
		case 0x1f43b675: // Cluster
			if segment == 0 {
				return 0, errWebM
			}
			clusterEnd, cluster = next, -1
			continue
		case 0x4489, 0x2ad7b1, 0xe7: // Duration, TimestampScale, Timestamp
			if size < 1 || size > 8 || (id == 0xe7 && start >= clusterEnd) || (id != 0xe7 && start >= infoEnd) {
				return 0, errWebM
			}
			buf = [8]byte{}
			if _, err = io.ReadFull(r, buf[8-size:]); err != nil {
				return 0, err
			}
			v := binary.BigEndian.Uint64(buf[:])
			switch id {
			case 0x4489:
				switch size {
				case 4:
					duration = float64(math.Float32frombits(uint32(v)))
				case 8:
					duration = math.Float64frombits(v)
				default:
					return 0, errWebM
				}
			case 0x2ad7b1:
				if v == 0 || v > 1e9 {
					return 0, errWebM
				}
				scale = int64(v)
			case 0xe7:
				if v > math.MaxInt64-32768 {
					return 0, errWebM
				}
				cluster = int64(v)
			}
		case 0xa3: // SimpleBlock: track, signed relative timestamp, flags, data
			if start >= clusterEnd || cluster < 0 || size < 5 {
				return 0, errWebM
			}
			track, err := webmInt(r, false)
			if err != nil || track <= 0 || next-pos() < 4 {
				return 0, errWebM
			}
			if _, err = io.ReadFull(r, buf[:2]); err != nil {
				return 0, err
			}
			t := cluster + int64(int16(binary.BigEndian.Uint16(buf[:2])))
			if t > latest {
				previous, latest = latest, t
			}
		}
		if _, err = r.Discard(int(next - pos())); err != nil {
			return 0, err
		}
		if duration > 0 && pos() == infoEnd {
			break
		}
		if pos() == segment {
			break
		}
	}
	unit := float64(scale) / 1e9
	if duration > 0 && !math.IsInf(duration, 0) {
		return duration * unit, nil
	}
	if latest < 0 {
		return 0, errWebM
	}
	frame := 0.020
	if previous >= 0 && float64(latest-previous)*unit <= 0.120 {
		frame = float64(latest-previous) * unit
	}
	return float64(latest)*unit + frame, nil
}
