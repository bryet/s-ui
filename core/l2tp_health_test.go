package core

import (
	"context"
	"errors"
	"github.com/alireza0/s-ui/core/manager"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/log"
	"testing"
)

type failedInbound struct{ inbound.Adapter }

func (*failedInbound) HealthError() error                             { return errors.New("listener stopped") }
func (*failedInbound) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (*failedInbound) Close() error                                   { return nil }
func TestCoreRecognizesFailedInbound(t *testing.T) {
	registry := inbound.NewRegistry()
	inbound.Register[struct{}](registry, "failed", func(context.Context, adapter.Router, log.ContextLogger, string, struct{}) (adapter.Inbound, error) {
		return &failedInbound{inbound.NewAdapter("failed", "test")}, nil
	})
	m := manager.NewInboundManager(log.NewNOPFactory().Logger(), registry, nil)
	if err := m.Create(context.Background(), nil, log.NewNOPFactory().Logger(), "test", "failed", &struct{}{}); err != nil {
		t.Fatal(err)
	}
	c := &Core{isRunning: true, instance: &Box{inbound: m}}
	if c.IsRunning() || c.HealthError() == nil {
		t.Fatal("dead listener reported healthy")
	}
}
