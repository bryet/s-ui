package core

import (
	"encoding/json"
	l2tp "github.com/alireza0/s-ui/core/protocol/l2tp"
	"github.com/sagernet/sing-box/option"
	"testing"
)

func TestL2TPConfigRegisteredAndParsed(t *testing.T) {
	core := NewCore()
	var inbound option.Inbound
	if err := inbound.UnmarshalJSONContext(core.ctx, []byte(`{"type":"l2tp","tag":"vpn","public_ip":"192.0.2.1","psk":"test","users":[{"name":"a","password":"b"}]}`)); err != nil {
		t.Fatal(err)
	}
	opts, ok := inbound.Options.(*l2tp.Options)
	if !ok || opts.Users[0].Name != "a" {
		t.Fatal("wrong option type")
	}
	raw, err := json.Marshal(opts)
	if err != nil || len(raw) == 0 {
		t.Fatal(err)
	}
}
