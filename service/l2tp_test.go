package service

import (
	"encoding/json"
	"regexp"
	"testing"

	"github.com/alireza0/s-ui/database/model"
)

func TestL2TPCredentialSupplementPriorityAndPreservation(t *testing.T) {
	cases := []struct{ config, want string }{
		{`{"mixed":{"password":"mixed-pass"},"socks":{"password":"socks-pass"}}`, "mixed-pass"},
		{`{"mixed":{"password":""},"socks":{"password":"socks-pass"}}`, "socks-pass"},
		{`{"hysteria":{"auth_str":"hysteria-pass"}}`, "hysteria-pass"},
		{`{"l2tp":{"name":"old","password":"custom long password"},"mixed":{"password":"other"}}`, "custom long password"},
	}
	for _, tc := range cases {
		client := model.Client{Name: "alice", Config: json.RawMessage(tc.config)}
		if _, err := ensureL2TPConfig(&client); err != nil {
			t.Fatal(err)
		}
		var cfg map[string]map[string]interface{}
		if err := json.Unmarshal(client.Config, &cfg); err != nil {
			t.Fatal(err)
		}
		if cfg["l2tp"]["password"] != tc.want || cfg["l2tp"]["name"] != "alice" {
			t.Fatal("wrong supplemental credentials")
		}
		if changed, err := ensureL2TPConfig(&client); err != nil || changed {
			t.Fatal("supplement not idempotent")
		}
	}
}

func TestL2TPMissingPasswordGeneratedOnceAndPersisted(t *testing.T) {
	db := jsonBlobTestDB(t)
	client := model.Client{Name: "legacy", Enable: true, Config: json.RawMessage(`{}`), Inbounds: json.RawMessage(`[2]`)}
	if err := db.Create(&client).Error; err != nil {
		t.Fatal(err)
	}
	if err := persistL2TPConfig(db, &client); err != nil {
		t.Fatal(err)
	}
	first := string(client.Config)
	var cfg map[string]map[string]string
	if err := json.Unmarshal(client.Config, &cfg); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[A-Za-z0-9]{10}$`).MatchString(cfg["l2tp"]["password"]) {
		t.Fatal("password format")
	}
	var reloaded model.Client
	if err := db.First(&reloaded, client.Id).Error; err != nil {
		t.Fatal(err)
	}
	if err := persistL2TPConfig(db, &reloaded); err != nil {
		t.Fatal(err)
	}
	if string(reloaded.Config) != first {
		t.Fatal("password changed on reload")
	}
}

func TestL2TPSupplementDoesNotOverwriteConcurrentEdit(t *testing.T) {
	db := jsonBlobTestDB(t)
	var stale model.Client
	if err := db.First(&stale).Error; err != nil {
		t.Fatal(err)
	}
	current := json.RawMessage(`{"l2tp":{"name":"alice","password":"new-custom"}}`)
	if err := db.Model(model.Client{}).Where("id = ?", stale.Id).Update("config", current).Error; err != nil {
		t.Fatal(err)
	}
	if err := persistL2TPConfig(db, &stale); err != nil {
		t.Fatal(err)
	}
	if string(stale.Config) != string(current) {
		t.Fatal("concurrent password overwritten")
	}
}

func TestL2TPRuntimeUsersAreBoundEnabledAndPersisted(t *testing.T) {
	db := jsonBlobTestDB(t)
	out, err := (&InboundService{}).addUsers(db, json.RawMessage(`{"type":"l2tp"}`), 2, "l2tp")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Users []struct{ Name, Password string }
	}
	if err := json.Unmarshal(out, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Users) != 1 || cfg.Users[0].Name != "alice" || cfg.Users[0].Password != "alice-pw" {
		t.Fatal("bound users mismatch")
	}
	var alice model.Client
	if err := db.Where("name = ?", "alice").First(&alice).Error; err != nil {
		t.Fatal(err)
	}
	var saved map[string]map[string]string
	if err := json.Unmarshal(alice.Config, &saved); err != nil {
		t.Fatal(err)
	}
	if saved["l2tp"]["password"] != cfg.Users[0].Password {
		t.Fatal("runtime credential not persisted")
	}
}

func TestL2TPRejectsGenericProxyOptions(t *testing.T) {
	for _, extra := range []string{`,"transport":{}`, `,"multiplex":{}`, `,"detour":"x"`, `,"listen":"::"`, `,"listen_port":4500`} {
		var in model.Inbound
		if err := in.UnmarshalJSON([]byte(`{"type":"l2tp","public_ip":"192.0.2.1","psk":"kept"` + extra + `}`)); err != nil {
			t.Fatal(err)
		}
		if err := validateL2TPInbound(&in); err == nil {
			t.Fatal("unsupported options accepted")
		}
	}
}
