package model

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestBatchUpdaterFinalFlushOnce(t *testing.T) {
	truncateTables(t)
	u := User{Username: "batch-test", Quota: 100}
	token := Token{Key: "batch-test", RemainQuota: 100}
	channel := Channel{Key: "batch-test"}
	require.NoError(t, DB.Create(&u).Error)
	require.NoError(t, DB.Create(&token).Error)
	require.NoError(t, DB.Create(&channel).Error)

	var b batchUpdater
	b.start(time.Hour)
	b.add(BatchUpdateTypeUserQuota, u.Id, -12)
	b.add(BatchUpdateTypeUserQuota, u.Id, 2)
	b.add(BatchUpdateTypeTokenQuota, token.Id, -10)
	b.add(BatchUpdateTypeUsedQuota, u.Id, 10)
	b.add(BatchUpdateTypeRequestCount, u.Id, 1)
	b.add(BatchUpdateTypeChannelUsedQuota, channel.Id, 10)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := b.shutdown(ctx); err != nil {
				t.Errorf("shutdown: %v", err)
			}
		})
	}
	wg.Wait()
	require.NoError(t, b.shutdown(ctx))
	require.NoError(t, DB.First(&u, u.Id).Error)
	require.NoError(t, DB.First(&token, token.Id).Error)
	require.NoError(t, DB.First(&channel, channel.Id).Error)
	require.Equal(t, 90, u.Quota)
	require.Equal(t, 10, u.UsedQuota)
	require.Equal(t, 1, u.RequestCount)
	require.Positive(t, u.LastAPIActivityAt)
	require.Equal(t, 90, token.RemainQuota)
	require.Equal(t, 10, token.UsedQuota)
	require.Equal(t, int64(10), channel.UsedQuota)
}

func TestBatchUpdaterPeriodicErrorNotReplayed(t *testing.T) {
	truncateTables(t)
	u := User{Username: "batch-error", Quota: 100}
	require.NoError(t, DB.Create(&u).Error)
	write := batchWriters[BatchUpdateTypeUserQuota]
	defer func() { batchWriters[BatchUpdateTypeUserQuota] = write }()
	started, release := make(chan struct{}), make(chan struct{})
	var attempts atomic.Int32
	batchWriters[BatchUpdateTypeUserQuota] = func(db *gorm.DB, id, delta int) error {
		if err := write(db, id, delta); err != nil {
			return err
		}
		if attempts.Add(1) == 1 {
			close(started)
			select {
			case <-release:
			case <-db.Statement.Context.Done():
			}
			return errors.New("commit acknowledgement lost")
		}
		return nil
	}
	var b batchUpdater
	b.add(BatchUpdateTypeUserQuota, u.Id, -10)
	b.start(5 * time.Millisecond)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	select {
	case <-started:
	case <-ctx.Done():
		_ = b.shutdown(ctx)
		t.Fatal("periodic write did not start")
	}
	b.add(BatchUpdateTypeUserQuota, u.Id, -3)
	go func() {
		<-b.stop
		close(release)
	}()
	require.ErrorContains(t, b.shutdown(ctx), "1 of 1 writes failed")
	require.Error(t, b.shutdown(ctx))
	require.Equal(t, int32(2), attempts.Load())
	require.NoError(t, DB.First(&u, u.Id).Error)
	require.Equal(t, 87, u.Quota)
}

func TestBatchUpdaterStopDeadlineAndDisabled(t *testing.T) {
	var b batchUpdater
	require.NoError(t, b.shutdown(t.Context()))
	write := batchWriters[BatchUpdateTypeUserQuota]
	defer func() { batchWriters[BatchUpdateTypeUserQuota] = write }()
	batchWriters[BatchUpdateTypeUserQuota] = func(db *gorm.DB, id, delta int) error {
		<-db.Statement.Context.Done()
		return db.Statement.Context.Err()
	}
	b.start(time.Hour)
	b.add(BatchUpdateTypeUserQuota, 1, -3)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, b.shutdown(ctx), context.DeadlineExceeded)
	select {
	case <-b.done:
	case <-time.After(time.Second):
		t.Fatal("worker did not exit after cancellation")
	}
}
