package util

import (
	"encoding/json"
	"testing"

	"github.com/alireza0/s-ui/database/model"
)

func TestL2TPDoesNotGenerateProxyOutboundOrLink(t *testing.T) {
	inbound := &model.Inbound{Type: "l2tp", OutJson: json.RawMessage(`{"type":"l2tp"}`)}
	if err := FillOutJson(inbound, "example.test"); err != nil {
		t.Fatal(err)
	}
	if string(inbound.OutJson) != "null" {
		t.Fatal("stale outbound retained")
	}
	if got := LinkGenerator(json.RawMessage(`{}`), inbound, "example.test", ""); len(got) != 0 {
		t.Fatal("pseudo link generated")
	}
}
