package database

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/alireza0/s-ui/database/model"

	"gorm.io/gorm"
)

// normalizeInboundEnable imports the old fork's Options.enable only when the
// upstream column did not exist. Once present, that column is authoritative.
// Run before AutoMigrate so its default cannot erase the legacy false values.
func normalizeInboundEnable(db *gorm.DB) error {
	if !db.Migrator().HasTable(&model.Inbound{}) {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		hadColumn := tx.Migrator().HasColumn(&model.Inbound{}, "Enable")
		if !hadColumn {
			if err := tx.Migrator().AddColumn(&model.Inbound{}, "Enable"); err != nil {
				return err
			}
		}
		var rows []model.Inbound
		if err := tx.Model(&model.Inbound{}).Select("id, tag, options").Scan(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			changed, err := stripLegacyInboundEnable(&row, !hadColumn)
			if err != nil {
				return err
			}
			if !changed {
				continue
			}
			updates := map[string]interface{}{"options": row.Options}
			if !hadColumn {
				updates["enable"] = row.Enable
			}
			if err := tx.Table("inbounds").Where("id = ?", row.Id).Updates(updates).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// stripLegacyInboundEnable normalizes a row in memory. Only schemas without
// the upstream enable column may import the legacy value from Options.
func stripLegacyInboundEnable(row *model.Inbound, importLegacy bool) (bool, error) {
	if importLegacy {
		row.Enable = true
	}
	if len(bytes.TrimSpace(row.Options)) == 0 {
		return false, nil
	}
	var options map[string]json.RawMessage
	if err := json.Unmarshal(row.Options, &options); err != nil {
		return false, fmt.Errorf("inbound %q legacy options: %w", row.Tag, err)
	}
	value, found := options["enable"]
	if !found {
		return false, nil
	}
	if importLegacy {
		var enabled *bool
		if err := json.Unmarshal(value, &enabled); err != nil {
			return false, fmt.Errorf("inbound %q legacy enable: %w", row.Tag, err)
		}
		row.Enable = enabled == nil || *enabled
	}
	delete(options, "enable")
	raw, err := json.Marshal(options)
	if err != nil {
		return false, err
	}
	row.Options = raw
	return true, nil
}
