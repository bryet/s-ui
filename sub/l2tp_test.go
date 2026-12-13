package sub

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/alireza0/s-ui/database/model"
)

func TestL2TPExcludedDespiteStaleOutbound(t *testing.T) {
	inbounds := []*model.Inbound{
		{Type: "l2tp", OutJson: json.RawMessage(`{"type":"socks","tag":"stale","server":"192.0.2.1","server_port":500}`)},
		{Type: "mixed", OutJson: json.RawMessage(`{"type":"l2tp","tag":"stale-type"}`)},
		{Type: "socks", OutJson: json.RawMessage(`{"type":"socks","tag":"normal","server":"example.test","server_port":1080}`), Addrs: json.RawMessage(`null`)},
	}
	outs, _, err := (&JsonService{}).getOutbounds(json.RawMessage(`{"socks":{"username":"alice","password":"x"}}`), inbounds, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(*outs) != 1 || (*outs)[0]["tag"] != "normal" {
		t.Fatal("L2TP leaked or ordinary node lost")
	}
}

func TestL2TPExcludedFromClashAndPlainLinks(t *testing.T) {
	outbounds := []map[string]interface{}{{"type": "l2tp", "tag": "native"}}
	result, err := (&ClashService{}).ConvertToClashMeta(&outbounds, "proxies: []\nproxy-groups: []\n")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result, "native") {
		t.Fatal("L2TP in Clash")
	}
	links := json.RawMessage(`[{"type":"local","uri":"l2tp://old"},{"type":"external","uri":" L2TP://external"},{"type":"local","uri":"socks://normal"}]`)
	got := (&LinkService{}).GetLinks(&links, "all", "")
	if len(got) != 1 || got[0] != "socks://normal" {
		t.Fatal("pseudo URI leaked")
	}
}
