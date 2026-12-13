package l2tp

import (
	"encoding/json"
	"testing"
)

func TestPanelOptionsDefaultsAndDormancy(t *testing.T) {
	opts := Options{PublicIP: "192.0.2.1", PSK: "existing short PSK"}
	if err := opts.Validate(); err != nil {
		t.Fatal(err)
	}
	if opts.Listen != "0.0.0.0" || opts.ListenPort != 500 || opts.Pool != "10.20.0.0/24" {
		t.Fatal("defaults")
	}
	if opts.PSK != "existing short PSK" {
		t.Fatal("custom PSK overwritten")
	}
}
func TestPanelOptionsRejectUnsupportedFields(t *testing.T) {
	for _, field := range []string{`"tls":{}`, `"transport":{}`, `"multiplex":{}`, `"detour":"x"`, `"limits":{"unknown":1}`} {
		var opts Options
		if err := json.Unmarshal([]byte(`{"public_ip":"192.0.2.1","psk":"x",`+field+`}`), &opts); err == nil {
			t.Fatal("unsupported field accepted")
		}
	}
}
func TestPanelUsersValidateBeforePublication(t *testing.T) {
	if err := ValidateUsers(nil); err != nil {
		t.Fatal(err)
	}
	for _, users := range [][]User{{{Name: "alice"}}, {{Password: "password"}}, {{Name: "alice", Password: "a"}, {Name: "alice", Password: "b"}}} {
		if err := ValidateUsers(users); err == nil {
			t.Fatal("invalid table")
		}
	}
}
