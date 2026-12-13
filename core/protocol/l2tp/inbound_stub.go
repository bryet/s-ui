//go:build !linux || !with_gvisor

package l2tp

import (
	"context"
	"fmt"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/log"
)

type Inbound struct{ inbound.Adapter }

func (*Inbound) Start(adapter.StartStage, *adapter.Scope) error { return unsupported() }
func (*Inbound) Close() error                                   { return nil }
func (*Inbound) UpdateUsers([]User) error                       { return unsupported() }
func (*Inbound) KickUserSessions(string) int                    { return 0 }
func (*Inbound) CloseUserSessions(map[string]struct{}) int      { return 0 }
func (*Inbound) HealthError() error                             { return unsupported() }
func unsupported() error                                        { return fmt.Errorf("l2tp: requires Linux and the with_gvisor build tag") }

func newInbound(_ context.Context, _ adapter.Router, _ log.ContextLogger, tag string, _ Options) (adapter.Inbound, error) {
	return &Inbound{Adapter: inbound.NewAdapter(Type, tag)}, nil
}
