package sub

import (
	"encoding/json"
	"github.com/alireza0/s-ui/database/model"
	"testing"
)

func TestL2TPStaleOutboundIsFiltered(t *testing.T) {
	j := JsonService{}
	out, tags, err := j.getOutbounds(json.RawMessage(`{"l2tp":{"password":"secret"}}`), []*model.Inbound{{Type: "l2tp", Tag: "native", OutJson: json.RawMessage(`{"type":"l2tp","tag":"native","psk":"secret"}`)}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(*out) != 0 || len(*tags) != 0 {
		t.Fatal("native VPN leaked into standard subscriptions")
	}
}
