package service

import (
	"encoding/json"
	"github.com/alireza0/s-ui/database/model"
	"testing"
)

func TestL2TPCredentialsPersistAndKeepExistingPassword(t *testing.T) {
	db := initUsersTestDB(t)
	s := &InboundService{}
	raw := json.RawMessage(`{"type":"l2tp"}`)
	first, err := s.initUsers(db, raw, "1", "l2tp")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.initUsers(db, raw, "1", "l2tp")
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatal("export regenerated password")
	}
	var in struct {
		Users []struct{ Name, Password string }
	}
	if err = json.Unmarshal(first, &in); err != nil {
		t.Fatal(err)
	}
	if len(in.Users) != 1 || in.Users[0].Name != "alice" || len(in.Users[0].Password) != 10 {
		t.Fatal("invalid user injection")
	}
	var bob model.Client
	db.First(&bob, 2)
	var cfg map[string]interface{}
	json.Unmarshal(bob.Config, &cfg)
	if cfg["l2tp"] != nil {
		t.Fatal("unselected user's credentials modified")
	}
}
func TestSetIdentityCreatesIndependentL2TPCredentials(t *testing.T) {
	c := model.Client{Name: "alice", Config: json.RawMessage(`{"trojan":{"name":"old","password":"proxy-password"},"l2tp":{"name":"old","password":"native-password"}}`)}
	if err := setConfigIdentity(&c); err != nil {
		t.Fatal(err)
	}
	var cfg map[string]map[string]string
	json.Unmarshal(c.Config, &cfg)
	if cfg["l2tp"]["name"] != "alice" || cfg["l2tp"]["password"] != "native-password" || cfg["trojan"]["password"] != "proxy-password" {
		t.Fatal("supplied secret overwritten")
	}
	c.Config = nil
	if err := setConfigIdentity(&c); err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(c.Config, &cfg)
	if len(cfg["l2tp"]["password"]) != 10 {
		t.Fatal("missing credential not generated")
	}
}


func TestMissingL2TPPasswordUsesSavedOrdinaryPassword(t *testing.T) {
	configs := map[string]map[string]interface{}{
		"mixed": {"username": "alice", "password": "saved-password"},
	}
	if err := fillL2TPCredentials(configs, "alice"); err != nil {
		t.Fatal(err)
	}
	if configs["l2tp"]["password"] != "saved-password" || configs["l2tp"]["name"] != "alice" {
		t.Fatal("native credentials differ from saved ordinary password")
	}
	if err := fillL2TPCredentials(configs, "alice"); err != nil {
		t.Fatal(err)
	}
	if configs["l2tp"]["password"] != "saved-password" {
		t.Fatal("native password changed on subsequent export")
	}
}
