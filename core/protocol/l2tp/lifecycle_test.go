//go:build linux && with_gvisor

package l2tp

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
)

func TestFirstAndLastUserStartStopTheListener(t *testing.T) {
	ike, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	port := uint16(ike.LocalAddr().(*net.UDPAddr).Port)
	_ = ike.Close()
	// This regression touches only loopback when later explicitly executed.
	natt, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 4500})
	if err != nil {
		t.Skip("loopback NAT-T port unavailable")
	}
	_ = natt.Close()
	i := &Inbound{ctx: context.Background(), logger: log.NewNOPFactory().Logger(), options: Options{Listen: "127.0.0.1", ListenPort: port, PublicIP: "192.0.2.1", PSK: "test", Pool: "10.20.0.0/24"}}
	t.Cleanup(func() { _ = i.Close() })
	if err := i.Start(adapter.StartStatePostStart, nil); err != nil {
		t.Fatal(err)
	}
	users := []User{{Name: "alice", Password: "saved"}}
	if err := i.UpdateUsers(users); err != nil {
		t.Fatal(err)
	}
	server := i.server
	if server == nil {
		t.Fatal("first user did not start listener")
	}
	if err := i.UpdateUsers(users); err != nil || i.server != server {
		t.Fatal("unchanged users rebound listener")
	}
	if err := i.UpdateUsers(nil); err != nil {
		t.Fatal(err)
	}
	if i.server != nil || i.HealthError() != nil {
		t.Fatal("last user did not leave healthy dormant object")
	}
	if err := i.UpdateUsers(users); err != nil {
		t.Fatal("restored users did not rebind", err)
	}
}
func TestDormantInboundHealthyAndCloseCannotRestart(t *testing.T) {
	i := &Inbound{ctx: context.Background(), options: Options{Listen: "0.0.0.0", ListenPort: 500, PublicIP: "192.0.2.1", PSK: "test", Pool: "10.20.0.0/24"}}
	if err := i.Start(adapter.StartStatePostStart, nil); err != nil {
		t.Fatal(err)
	}
	if i.server != nil || i.HealthError() != nil {
		t.Fatal("empty users should not bind")
	}
	if err := i.UpdateUsers([]User{{Name: "alice"}}); err == nil || len(i.options.Users) != 0 {
		t.Fatal("invalid table was published")
	}
	if err := i.Close(); err != nil {
		t.Fatal(err)
	}
	if err := i.UpdateUsers([]User{{Name: "alice", Password: "test"}}); !errors.Is(err, net.ErrClosed) {
		t.Fatal("closed inbound restarted")
	}
	if err := i.Close(); err != nil {
		t.Fatal("close not idempotent")
	}
}
