//go:build linux && with_gvisor

package l2tp

import (
	"context"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"net"
	"net/netip"
	"testing"
)

func TestFirstLastUserListenerLifecycle(t *testing.T) {
	probe, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.2")})
	if err != nil {
		t.Fatal(err)
	}
	port := probe.LocalAddr().(*net.UDPAddr).Port
	probe.Close()
	options := Options{Listen: "127.0.0.2", PublicIP: "127.0.0.2", ListenPort: uint16(port), PSK: "test", Pool: "10.20.0.0/24"}
	if err = options.validate(); err != nil {
		t.Fatal(err)
	}
	candidate, err := newInbound(context.Background(), nil, log.NewNOPFactory().Logger(), "test", options)
	if err != nil {
		t.Fatal(err)
	}
	in := candidate.(*Inbound)
	defer in.Close()
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	defer scope.Close()
	if err = in.Start(adapter.StartStateInitialize, scope); err != nil {
		t.Fatal(err)
	}
	if err = in.Start(adapter.StartStatePostStart, scope); err != nil {
		t.Fatal(err)
	}
	if in.server != nil {
		t.Fatal("empty inbound started listener")
	}
	if err = in.UpdateUsers([]User{{"a", "one"}, {"b", "two"}}); err != nil {
		t.Fatal(err)
	}
	first := in.server
	if first == nil {
		t.Fatal("first user did not start listener")
	}
	if err = in.UpdateUsers([]User{{"b", "two"}}); err != nil {
		t.Fatal(err)
	}
	if in.server != first {
		t.Fatal("user update rebuilt listener")
	}
	if err = in.UpdateUsers(nil); err != nil {
		t.Fatal(err)
	}
	if in.server != nil || in.HealthError() != nil {
		t.Fatal("admin close reported failure")
	}
	rebound, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.2"), Port: 4500})
	if err != nil {
		t.Fatal("NAT-T leaked", err)
	}
	rebound.Close()
	if err = in.UpdateUsers([]User{{"b", "two"}}); err != nil {
		t.Fatal(err)
	}
	if in.server == nil {
		t.Fatal("user re-add did not restart")
	}
}
func TestStackReservationReleasedOnDeviceClose(t *testing.T) {
	in := &Inbound{ctx: context.Background(), logger: log.NewNOPFactory().Logger(), budget: newResourceBudget(ResourceLimits{})}
	device, err := newSessionDevice(context.Background(), in, "a", netip.MustParseAddr("10.20.0.2"), netip.MustParsePrefix("10.20.0.1/24"), 1400)
	if err != nil {
		t.Fatal(err)
	}
	device.Close()
	device.Close()
	if in.budget.sessions != 0 || in.budget.memory != 0 {
		t.Fatal("stack reservation leaked")
	}
}
