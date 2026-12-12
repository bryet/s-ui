package util

import (
	"encoding/json"
	"github.com/alireza0/s-ui/database/model"
	"testing"
)

func TestL2TPDoesNotGenerateUnsupportedSubscription(t *testing.T) {
	in := model.Inbound{Type: "l2tp", Tag: "native", Options: json.RawMessage(`{"listen_port":500,"psk":"secret"}`), OutJson: json.RawMessage(`{"type":"l2tp","psk":"secret"}`)}
	if err := FillOutJson(&in, "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if string(in.OutJson) != "{}" {
		t.Fatal("stale out_json remained")
	}
	if links := LinkGenerator(json.RawMessage(`{"l2tp":{"name":"a","password":"b"}}`), &in, "192.0.2.1", ""); len(links) != 0 {
		t.Fatal("unsupported URI generated")
	}
}
