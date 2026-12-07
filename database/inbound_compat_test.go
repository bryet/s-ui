package database

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/alireza0/s-ui/database/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func legacyEnableDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "legacy.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Exec(`CREATE TABLE inbounds (id INTEGER PRIMARY KEY, type TEXT, tag TEXT, options BLOB)`).Error; err != nil {
		t.Fatal(err)
	}
	return db
}

func TestLegacyEnableNormalizationPreservesDisabledAndOptions(t *testing.T) {
	db := legacyEnableDB(t)
	for i, options := range []string{`{"enable":false,"psk":"test-only"}`, `{"enable":true}`, `{}`, `{"enable":null}`} {
		if err := db.Exec("INSERT INTO inbounds (id, type, tag, options) VALUES (?, 'l2tp', ?, ?)", i+1, string(rune('a'+i)), []byte(options)).Error; err != nil {
			t.Fatal(err)
		}
	}
	for attempt := 0; attempt < 2; attempt++ {
		if err := normalizeInboundEnable(db); err != nil {
			t.Fatal(err)
		}
		var rows []model.Inbound
		if err := db.Order("id").Find(&rows).Error; err != nil {
			t.Fatal(err)
		}
		for i, row := range rows {
			if row.Enable != (i != 0) {
				t.Fatalf("row %d enable=%v", i, row.Enable)
			}
			var options map[string]interface{}
			if err := json.Unmarshal(row.Options, &options); err != nil {
				t.Fatal(err)
			}
			if _, found := options["enable"]; found {
				t.Fatal("legacy flag left as a second source of truth")
			}
			if i == 0 && options["psk"] != "test-only" {
				t.Fatal("normalization overwrote protocol fields")
			}
		}
	}
}

func TestLegacyEnableNormalizationFailureRollsBack(t *testing.T) {
	db := legacyEnableDB(t)
	if err := db.Exec(`INSERT INTO inbounds VALUES (1, 'l2tp', 'a', '{"enable":false}'), (2, 'l2tp', 'b', '{"enable":"invalid"}')`).Error; err != nil {
		t.Fatal(err)
	}
	if err := normalizeInboundEnable(db); err == nil {
		t.Fatal("invalid legacy flag was silently accepted")
	}
	if db.Migrator().HasColumn(&model.Inbound{}, "Enable") {
		t.Fatal("failed conversion committed its schema change")
	}
	var raw string
	if err := db.Raw("SELECT CAST(options AS TEXT) FROM inbounds WHERE id = 1").Scan(&raw).Error; err != nil {
		t.Fatal(err)
	}
	if raw != `{"enable":false}` {
		t.Fatal("failed conversion changed an earlier row")
	}
}

func TestUpstreamEnableColumnWinsAndBackupKeepsFalse(t *testing.T) {
	src := legacyEnableDB(t)
	if err := src.Exec("ALTER TABLE inbounds ADD COLUMN enable NUMERIC DEFAULT true").Error; err != nil {
		t.Fatal(err)
	}
	if err := src.Exec(`INSERT INTO inbounds VALUES (1, 'l2tp', 'a', '{"enable":true,"psk":"test-only"}', false)`).Error; err != nil {
		t.Fatal(err)
	}
	dst := legacyEnableDB(t)
	if err := dst.AutoMigrate(&model.Inbound{}); err != nil {
		t.Fatal(err)
	}
	if err := copyInboundRows(src, dst); err != nil {
		t.Fatal(err)
	}
	var got model.Inbound
	if err := dst.First(&got, 1).Error; err != nil {
		t.Fatal(err)
	}
	if got.Enable {
		t.Fatal("copying a backup re-enabled a disabled inbound")
	}
	var options map[string]interface{}
	if err := json.Unmarshal(got.Options, &options); err != nil {
		t.Fatal(err)
	}
	if _, found := options["enable"]; found || options["psk"] != "test-only" {
		t.Fatal("backup did not normalize metadata without losing protocol fields")
	}
	var sourceOptions string
	if err := src.Raw("SELECT CAST(options AS TEXT) FROM inbounds WHERE id = 1").Scan(&sourceOptions).Error; err != nil {
		t.Fatal(err)
	}
	if sourceOptions != `{"enable":true,"psk":"test-only"}` {
		t.Fatal("downloading a backup changed the source options")
	}
}

func TestLegacyInboundBackupDoesNotModifySource(t *testing.T) {
	src := legacyEnableDB(t)
	if err := src.Exec(`INSERT INTO inbounds VALUES (1, 'l2tp', 'a', '{"enable":false}'), (2, 'l2tp', 'b', '{}')`).Error; err != nil {
		t.Fatal(err)
	}
	dst := legacyEnableDB(t)
	if err := dst.AutoMigrate(&model.Inbound{}); err != nil {
		t.Fatal(err)
	}
	if err := copyInboundRows(src, dst); err != nil {
		t.Fatal(err)
	}
	if src.Migrator().HasColumn(&model.Inbound{}, "Enable") {
		t.Fatal("copying a backup changed the source schema")
	}
	var sourceOptions string
	if err := src.Raw("SELECT CAST(options AS TEXT) FROM inbounds WHERE id = 1").Scan(&sourceOptions).Error; err != nil {
		t.Fatal(err)
	}
	if sourceOptions != `{"enable":false}` {
		t.Fatal("copying a backup changed legacy source metadata")
	}
	var rows []model.Inbound
	if err := dst.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Enable || !rows[1].Enable {
		t.Fatal("legacy backup did not preserve explicit false and default true")
	}
}

func TestInvalidLegacyInboundBackupRollsBackDestination(t *testing.T) {
	src := legacyEnableDB(t)
	if err := src.Exec(`INSERT INTO inbounds VALUES (1, 'l2tp', 'a', '{"enable":false}'), (2, 'l2tp', 'b', '{"enable":"invalid"}')`).Error; err != nil {
		t.Fatal(err)
	}
	dst := legacyEnableDB(t)
	if err := dst.AutoMigrate(&model.Inbound{}); err != nil {
		t.Fatal(err)
	}
	if err := copyInboundRows(src, dst); err == nil {
		t.Fatal("invalid legacy flag was silently copied")
	}
	var count int64
	if err := dst.Model(&model.Inbound{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("failed backup left partially copied inbound rows")
	}
	if src.Migrator().HasColumn(&model.Inbound{}, "Enable") {
		t.Fatal("failed backup changed the source schema")
	}
}

func TestUpstreamEnableColumnIgnoresStaleMalformedMetadata(t *testing.T) {
	db := legacyEnableDB(t)
	if err := db.Exec("ALTER TABLE inbounds ADD COLUMN enable NUMERIC DEFAULT true").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO inbounds VALUES (1, 'l2tp', 'a', '{"enable":"obsolete"}', false)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := normalizeInboundEnable(db); err != nil {
		t.Fatal(err)
	}
	var got model.Inbound
	if err := db.First(&got, 1).Error; err != nil {
		t.Fatal(err)
	}
	if got.Enable || string(got.Options) != `{}` {
		t.Fatal("obsolete metadata overrode the authoritative enable column")
	}
}
