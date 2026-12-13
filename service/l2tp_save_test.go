package service

import (
	"encoding/json"
	"testing"

	"github.com/alireza0/s-ui/database/model"
)

func TestL2TPSaveNewEditAndBulkPersistCredentials(t *testing.T) {
	db := jsonBlobTestDB(t)
	service := &ClientService{}
	for _, entry := range []struct{ act, data string }{
		{"new", `{"name":"native","enable":true,"config":{"mixed":{"username":"old","password":"shared"}},"inbounds":[],"links":[]}`},
		{"addbulk", `[{"name":"bulk-one","enable":true,"config":{},"inbounds":[],"links":[]},{"name":"bulk-two","enable":true,"config":{"l2tp":{"password":"custom"}},"inbounds":[],"links":[]}]`},
	} {
		if _, err := service.Save(db, entry.act, json.RawMessage(entry.data), "example.test"); err != nil {
			t.Fatal(err)
		}
	}
	var client model.Client
	if err := db.Where("name = ?", "native").First(&client).Error; err != nil {
		t.Fatal(err)
	}
	var cfg map[string]map[string]string
	if err := json.Unmarshal(client.Config, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["l2tp"]["name"] != "native" || cfg["l2tp"]["password"] != "shared" {
		t.Fatal("new credentials")
	}
	client.Name = "renamed"
	data, err := json.Marshal(client)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Save(db, "edit", data, "example.test"); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&client, client.Id).Error; err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(client.Config, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["l2tp"]["name"] != "renamed" || cfg["l2tp"]["password"] != "shared" {
		t.Fatal("edit reset password or stale name")
	}
	for _, name := range []string{"bulk-one", "bulk-two"} {
		var saved model.Client
		if err := db.Where("name = ?", name).First(&saved).Error; err != nil {
			t.Fatal(err)
		}
		var credentials map[string]map[string]string
		if err := json.Unmarshal(saved.Config, &credentials); err != nil {
			t.Fatal(err)
		}
		if credentials["l2tp"]["name"] != name || credentials["l2tp"]["password"] == "" {
			t.Fatal("bulk credentials")
		}
		if name == "bulk-two" && credentials["l2tp"]["password"] != "custom" {
			t.Fatal("bulk custom password reset")
		}
	}
}
