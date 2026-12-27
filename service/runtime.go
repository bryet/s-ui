package service

import (
	"errors"
	"fmt"
	"mime/multipart"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alireza0/s-ui/database"
	"github.com/alireza0/s-ui/database/model"
	"github.com/alireza0/s-ui/logger"
)

// Each APP.Start builds a fresh Runtime shared by both HTTP servers and cron.
// A stopped runtime never accepts work again, even if an old handler is late.
type Runtime struct {
	mu            sync.RWMutex
	stopped       bool
	restored      chan struct{}
	enableTraffic bool
	bucketSeconds int64
}

func NewRuntime(enableTraffic bool, bucketSeconds int64) *Runtime {
	return &Runtime{restored: make(chan struct{}), enableTraffic: enableTraffic, bucketSeconds: bucketSeconds}
}

func (r *Runtime) Restored() <-chan struct{} { return r.restored }

// Operation covers a whole request or job, including work between DB calls.
type Operation struct {
	runtime   *Runtime
	exclusive bool
}

func (r *Runtime) Begin() *Operation {
	if !r.mu.TryRLock() {
		return nil
	}
	if r.stopped {
		r.mu.RUnlock()
		return nil
	}
	return &Operation{runtime: r}
}

func (op *Operation) End() {
	if op.exclusive {
		op.runtime.mu.Unlock()
	} else {
		op.runtime.mu.RUnlock()
	}
}

// Restore promotes the authenticated upload to the only operation left.
// Drop the read lock first, then recheck for another restore or shutdown.
// Keep exclusivity until the handler finishes reading the new panel address.
func (op *Operation) Restore(file multipart.File) ([]string, error) {
	r := op.runtime
	r.mu.RUnlock()
	r.mu.Lock()
	op.exclusive = true
	if r.stopped {
		return nil, errors.New("panel is restarting")
	}
	// A config save may have returned while its core restart is still queued.
	configRestarts.Wait()
	wasRunning := false
	cleared, err := database.ImportDB(file, func() error {
		wasRunning = corePtr != nil && corePtr.IsRunning()
		return r.stopAndFlush()
	})
	if err != nil {
		if wasRunning {
			if startErr := (&ConfigService{}).StartCore(); startErr != nil {
				err = errors.Join(err, fmt.Errorf("restarting core after failed import: %w", startErr))
			}
		}
		return nil, err
	}
	r.stopped = true
	atomic.StoreInt64(&LastUpdate, time.Now().Unix())
	close(r.restored)
	return cleared, nil
}

// Stop waits for admitted work before stopping the core. A successful restore
// already flushed to the old pool, so it must never flush again to the new one.
func (r *Runtime) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return
	}
	r.stopped = true
	configRestarts.Wait()
	if err := r.stopAndFlush(); err != nil {
		logger.Warning("stopping core and saving final traffic: ", err)
	}
}

func (r *Runtime) stopAndFlush() error {
	var drained []model.Stats
	var stopErr error
	if corePtr != nil {
		box := corePtr.GetInstance()
		stopErr = (&ConfigService{}).StopCore()
		if box != nil && box.SessionTracker() != nil {
			drained = *box.SessionTracker().GetStats()
		}
	}
	if err := saveStats(database.GetDB(), drained, r.enableTraffic, r.bucketSeconds); err != nil {
		return errors.Join(stopErr, fmt.Errorf("saving final traffic: %w", err))
	}
	statsMu.Lock()
	onlineResources = &onlines{}
	statsMu.Unlock()
	return stopErr
}
