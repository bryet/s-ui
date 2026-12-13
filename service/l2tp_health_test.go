package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/service"
)

type failedListenerFixture struct {
	inbound.Adapter
	failed atomic.Bool
	closed atomic.Bool
}

func (f *failedListenerFixture) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage == adapter.StartStateInitialize {
		scope.Add(func() error { f.closed.Store(true); return nil })
	}
	return nil
}
func (f *failedListenerFixture) HealthError() error {
	if f.failed.Load() {
		return errors.New("listener stopped")
	}
	return nil
}

// Written only; runtime verification is deferred by the source-only request.
func TestWatchdogClosesFailedInstanceEvenDuringCooldown(t *testing.T) {
	s := lifecycleService(t)
	registry := service.FromContext[adapter.InboundRegistry](corePtr.GetCtx()).(*inbound.Registry)
	fixture := &failedListenerFixture{Adapter: inbound.NewAdapter("health-fixture", "listener")}
	inbound.Register[struct{}](registry, "health-fixture", func(context.Context, adapter.Router, log.ContextLogger, string, struct{}) (adapter.Inbound, error) {
		return fixture, nil
	})
	if err := corePtr.Start([]byte(`{"log":{"level":"error"},"inbounds":[{"type":"health-fixture","tag":"listener"}]}`)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = corePtr.Stop() })
	fixture.failed.Store(true)
	if corePtr.IsRunning() || corePtr.HealthError() == nil {
		t.Fatal("failed listener reported healthy")
	}
	setFailTime(t, time.Now())
	if err := s.StartCore(); err != nil {
		t.Fatal(err)
	}
	if corePtr.GetInstance() != nil || !fixture.closed.Load() {
		t.Fatal("failed instance survived watchdog cooldown")
	}
}
