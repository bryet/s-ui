package service

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"

	"github.com/alireza0/s-ui/database/model"
	"gorm.io/gorm"
)

func fillL2TPCredentials(configs map[string]map[string]interface{}, name string) error {
	cfg := configs["l2tp"]
	if cfg == nil {
		cfg = make(map[string]interface{})
		configs["l2tp"] = cfg
	}
	password, _ := cfg["password"].(string)
	if password == "" {
		// Reuse an existing ordinary protocol password when adding native VPN
		// credentials to a saved client. Preserve explicit L2TP credentials.
		for _, protocol := range []string{"mixed", "socks", "http", "anytls", "trojan", "naive", "hysteria2", "tuic"} {
			if saved, ok := configs[protocol]["password"].(string); ok && saved != "" {
				password = saved
				break
			}
		}
		if password == "" {
			password, _ = configs["hysteria"]["auth_str"].(string)
		}
		cfg["password"] = password
	}
	if password == "" {
		// Match the panel's 10-character alphanumeric password generator.
		// Preserve existing passwords; this only fills missing credentials.
		const alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
		var generated [10]byte
		limit := big.NewInt(int64(len(alphabet)))
		for i := range generated {
			index, err := rand.Int(rand.Reader, limit)
			if err != nil {
				return err
			}
			generated[i] = alphabet[index.Int64()]
		}
		cfg["password"] = string(generated[:])
	}
	cfg["name"] = name
	delete(cfg, "username")
	return nil
}

// Backfill selected existing clients once; never regenerate on configuration
// export. The surrounding transaction persists the exact password exported.
func ensureL2TPCredentials(db *gorm.DB, condition string, args []any) error {
	var clients []model.Client
	if err := db.Raw("SELECT * FROM clients WHERE "+condition, args...).Scan(&clients).Error; err != nil {
		return err
	}
	for _, client := range clients {
		configs := make(map[string]map[string]interface{})
		if len(client.Config) > 0 && string(client.Config) != "null" {
			if err := json.Unmarshal(client.Config, &configs); err != nil {
				return fmt.Errorf("invalid credentials for client %d: %w", client.Id, err)
			}
		}
		if configs == nil {
			configs = make(map[string]map[string]interface{})
		}
		if err := fillL2TPCredentials(configs, client.Name); err != nil {
			return err
		}
		raw, err := json.Marshal(configs)
		if err != nil {
			return err
		}
		if err = db.Model(&model.Client{}).Where("id = ?", client.Id).Update("config", json.RawMessage(raw)).Error; err != nil {
			return err
		}
	}
	return nil
}
