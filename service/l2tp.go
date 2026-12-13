package service

import (
	"crypto/rand"
	"encoding/json"
	"fmt"

	protocol "github.com/alireza0/s-ui/core/protocol/l2tp"
	"github.com/alireza0/s-ui/database/model"
	"gorm.io/gorm"
)

func validateL2TPInbound(inbound *model.Inbound) error {
	if inbound.Type != "l2tp" {
		return nil
	}
	if inbound.TlsId != 0 {
		return fmt.Errorf("l2tp: TLS is not supported")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(inbound.Options, &fields); err != nil {
		return err
	}
	allowed := map[string]bool{"listen": true, "listen_port": true, "public_ip": true, "psk": true, "pool": true, "limits": true}
	for key := range fields {
		if !allowed[key] {
			return fmt.Errorf("l2tp: unsupported option %q", key)
		}
	}
	var options protocol.Options
	if err := json.Unmarshal(inbound.Options, &options); err != nil {
		return err
	}
	if err := options.Validate(); err != nil {
		return err
	}
	encoded, err := json.Marshal(options)
	if err != nil {
		return err
	}
	inbound.Options = encoded
	inbound.OutJson = json.RawMessage(`null`)
	inbound.Addrs = json.RawMessage(`null`)
	return nil
}

var l2tpPasswordSources = []string{"mixed", "socks", "http", "anytls", "trojan", "naive", "hysteria2", "tuic"}

func newL2TPPassword() (string, error) {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	out := make([]byte, 10)
	for n := 0; n < len(out); {
		var b [1]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "", err
		}
		if b[0] >= 248 {
			continue
		}
		out[n] = alphabet[int(b[0])%len(alphabet)]
		n++
	}
	return string(out), nil
}

// Ensure a stable, persisted L2TP credential. Nonempty custom values are never
// truncated or reset. Name comes solely from the global database client name.
func ensureL2TPConfig(client *model.Client) (bool, error) {
	var configs map[string]map[string]interface{}
	if len(client.Config) > 0 {
		if err := json.Unmarshal(client.Config, &configs); err != nil {
			return false, err
		}
	}
	if configs == nil {
		configs = make(map[string]map[string]interface{})
	}
	cfg := configs["l2tp"]
	if cfg == nil {
		cfg = make(map[string]interface{})
		configs["l2tp"] = cfg
	}
	password, _ := cfg["password"].(string)
	if password == "" {
		for _, key := range l2tpPasswordSources {
			if value, ok := configs[key]["password"].(string); ok && value != "" {
				password = value
				break
			}
		}
		if password == "" {
			password, _ = configs["hysteria"]["auth_str"].(string)
		}
		if password == "" {
			var err error
			password, err = newL2TPPassword()
			if err != nil {
				return false, err
			}
		}
	}
	if cfg["name"] == client.Name && cfg["password"] == password {
		return false, nil
	}
	cfg["name"], cfg["password"] = client.Name, password
	encoded, err := json.Marshal(configs)
	if err != nil {
		return false, err
	}
	client.Config = encoded
	return true, nil
}

func persistL2TPConfig(db *gorm.DB, client *model.Client) error {
	for attempt := 0; attempt < 8; attempt++ {
		original := append(json.RawMessage(nil), client.Config...)
		changed, err := ensureL2TPConfig(client)
		if err != nil || !changed {
			return err
		}
		if client.Id == 0 {
			return fmt.Errorf("l2tp: cannot persist unnamed client record")
		}
		query := db.Model(model.Client{}).Where("id = ? AND name = ?", client.Id, client.Name)
		if len(original) == 0 {
			query = query.Where("config IS NULL OR length(config) = 0")
		} else {
			query = query.Where("config = ?", original)
		}
		result := query.Update("config", client.Config)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 0 {
			return nil
		}
		// A concurrent edit won: reload it, never overwrite its password/name.
		if err := db.Where("id = ?", client.Id).First(client).Error; err != nil {
			return err
		}
	}
	return fmt.Errorf("l2tp: client changed during credential supplementation")
}

func l2tpUsers(db *gorm.DB, condition string, args []any) ([]json.RawMessage, error) {
	var clients []model.Client
	if err := db.Where("enable = true AND "+condition, args...).Find(&clients).Error; err != nil {
		return nil, err
	}
	users := make([]json.RawMessage, 0, len(clients))
	for n := range clients {
		client := &clients[n]
		if err := persistL2TPConfig(db, client); err != nil {
			return nil, err
		}
		if !client.Enable {
			continue
		}
		var configs map[string]json.RawMessage
		if err := json.Unmarshal(client.Config, &configs); err != nil {
			return nil, err
		}
		users = append(users, configs["l2tp"])
	}
	return users, nil
}
