//go:build !linux || !with_gvisor

package l2tp

import (
	"context"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/adapter"
)

func TestUnsupportedInboundExplicitlyFails(t *testing.T) {
	in, err := newInbound(context.Background(), nil, nil, "l2tp", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := in.Start(adapter.StartStateInitialize, nil); err == nil || !strings.Contains(err.Error(), "with_gvisor") {
		t.Fatal("unsupported platform claimed success")
	}
}
