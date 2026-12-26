package model

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	BatchUpdateTypeUserQuota = iota
	BatchUpdateTypeTokenQuota
	BatchUpdateTypeUsedQuota
	BatchUpdateTypeChannelUsedQuota
	BatchUpdateTypeRequestCount
	BatchUpdateTypeCount
)

type batchRecords [BatchUpdateTypeCount]map[int]int

type batchUpdater struct {
	mu      sync.Mutex
	pending batchRecords
	stop    chan struct{}
	done    chan struct{}
	cancel  context.CancelFunc
	closing bool
	closed  bool
	err     error // published by closing done
}

var quotaBatches batchUpdater

func InitBatchUpdater() {
	interval := time.Duration(common.BatchUpdateInterval) * time.Second
	if interval <= 0 {
		common.SysError("invalid BATCH_UPDATE_INTERVAL; using 5 seconds")
		interval = 5 * time.Second
	}
	quotaBatches.start(interval)
}

func (b *batchUpdater) start(interval time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.cancel = cancel
	b.stop, b.done = make(chan struct{}), make(chan struct{})
	go b.run(ctx, interval)
}

// A single worker owns both periodic and final writes. A stop request never
// cancels a write in progress unless the caller's shutdown budget expires.
func (b *batchUpdater) run(ctx context.Context, interval time.Duration) {
	defer close(b.done)
	defer b.cancel()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
		case <-b.stop:
		}
		b.mu.Lock()
		records := b.pending
		b.pending = batchRecords{}
		var total int
		for _, store := range records {
			total += len(store)
		}
		if b.closing && (total == 0 || ctx.Err() != nil) {
			b.closed = true
			b.mu.Unlock()
			if total > 0 {
				b.err = fmt.Errorf("%d batch writes unattempted: %w", total, ctx.Err())
				common.SysError(b.err.Error())
			}
			return
		}
		b.mu.Unlock()
		if err := flushBatch(ctx, records, total); err != nil {
			common.SysError("batch update incomplete: " + err.Error())
			if b.err == nil {
				b.err = err
			}
		}
	}
}

func StopBatchUpdater(ctx context.Context) error {
	return quotaBatches.shutdown(ctx)
}

func (b *batchUpdater) shutdown(ctx context.Context) error {
	b.mu.Lock()
	if b.done == nil {
		b.mu.Unlock()
		return nil
	}
	if ctx.Err() != nil {
		b.cancel()
	}
	if !b.closing {
		b.closing = true
		close(b.stop)
	}
	b.mu.Unlock()
	select {
	case <-b.done:
		return b.err
	case <-ctx.Done():
		b.cancel()
		return ctx.Err()
	}
}

func addNewRecord(kind, id, value int) {
	quotaBatches.add(kind, id, value)
}

func (b *batchUpdater) add(kind, id, value int) {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		// Do not race DB.Close or queue a delta that can never be flushed.
		common.SysError(fmt.Sprintf("batch updater already stopped; unapplied kind=%d id=%d delta=%d", kind, id, value))
		return
	}
	if b.pending[kind] == nil {
		b.pending[kind] = make(map[int]int)
	}
	b.pending[kind][id] += value
	b.mu.Unlock()
}

var batchWriters = [BatchUpdateTypeCount]func(*gorm.DB, int, int) error{
	BatchUpdateTypeUserQuota:        increaseUserQuota,
	BatchUpdateTypeTokenQuota:       increaseTokenQuota,
	BatchUpdateTypeUsedQuota:        updateUserUsedQuota,
	BatchUpdateTypeChannelUsedQuota: updateChannelUsedQuota,
	BatchUpdateTypeRequestCount:     updateUserRequestCount,
}

func flushBatch(ctx context.Context, records batchRecords, total int) error {
	var attempted, failed int
	if total == 0 {
		return nil
	}
	db := DB.WithContext(ctx)
	for kind, store := range records {
		for id, delta := range store {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("%d failed, %d unattempted: %w", failed, total-attempted, err)
			}
			attempted++
			// An error can follow a successful commit. Never requeue a delta.
			if err := batchWriters[kind](db, id, delta); err != nil {
				failed++
				common.SysError(fmt.Sprintf("batch update failed, not retrying: kind=%d id=%d delta=%d error=%v", kind, id, delta, err))
			}
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d writes failed; check batch update logs", failed, total)
	}
	return nil
}

func RecordExist(err error) (bool, error) {
	if err == nil {
		return true, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return false, err
}

func shouldUpdateRedis(fromDB bool, err error) bool {
	return common.RedisEnabled && fromDB && err == nil
}
