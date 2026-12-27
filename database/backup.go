package database

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"io"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/alireza0/s-ui/cmd/migration"
	"github.com/alireza0/s-ui/config"
	"github.com/alireza0/s-ui/database/model"
	"github.com/alireza0/s-ui/logger"
	"github.com/alireza0/s-ui/util/common"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// Keep the database path stable between locating the live file and opening
// the snapshot. Exports may run concurrently, but a restore replaces the file.
var backupMu sync.RWMutex

func GetDb(exclude string) ([]byte, error) {
	backupMu.RLock()
	defer backupMu.RUnlock()
	var path string
	if err := db.Raw("SELECT file FROM pragma_database_list WHERE name = 'main'").Scan(&path).Error; err != nil {
		return nil, err
	}
	return BackupFrom(path, exclude)
}

// BackupFrom opens the source read-only. In particular the CLI must not create
// or migrate a database just because an operator requested a backup.
func BackupFrom(path, exclude string) ([]byte, error) {
	if path == "" {
		return nil, fmt.Errorf("backup requires a file-backed database")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(abs); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, fmt.Errorf("backup requires an existing SQLite database")
	}
	source := "file:" + (&url.URL{Path: filepath.ToSlash(abs)}).EscapedPath() + "?mode=ro"
	excluded := make(map[string]bool)
	for _, name := range strings.Split(exclude, ",") {
		excluded[strings.TrimSpace(name)] = true
	}

	dir, err := os.MkdirTemp("", config.GetName()+"-backup-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	dbPath := filepath.Join(dir, "backup.db")
	dest, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		return nil, err
	}
	pool, err := dest.DB()
	if err != nil {
		return nil, err
	}
	defer pool.Close()
	if err := dest.AutoMigrate(schemaModels()...); err != nil {
		return nil, err
	}

	// One transaction pins the same source snapshot across tables. Copy rows
	// directly, avoiding parameter limits and ORM defaults on false/zero values.
	err = dest.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("ATTACH DATABASE ? AS original", source).Error; err != nil {
			return fmt.Errorf("opening backup source: %w", err)
		}
		for _, table := range schema() {
			if excluded[table.name] {
				continue
			}
			// Use the destination schema: old databases may have extra columns
			// or a different column order. Only local model names enter the SQL.
			var cols []string
			if err := tx.Raw("SELECT name FROM pragma_table_info(?, 'main') ORDER BY cid", table.name).Scan(&cols).Error; err != nil {
				return err
			}
			fields := "`" + strings.Join(cols, "`,`") + "`"
			query := fmt.Sprintf("INSERT INTO main.`%s` (%s) SELECT %s FROM original.`%s`", table.name, fields, fields, table.name)
			if err := tx.Exec(query).Error; err != nil {
				return fmt.Errorf("backing up %s: %w", table.name, err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := pool.Close(); err != nil {
		return nil, err
	}
	return os.ReadFile(dbPath)
}

// ImportDB replaces the live database with the upload and restarts the app.
// It returns the TLS settings it had to clear because this server cannot load
// the certificate they point at (see clearUnusableTLS).
func ImportDB(file multipart.File) ([]string, error) {
	cleared, err := importDB(file)
	if err != nil {
		return nil, err
	}

	// Restart app
	if err = SendSighup(); err != nil {
		return cleared, common.NewErrorf("Error restarting app: %v", err)
	}

	return cleared, nil
}

func importDB(file multipart.File) ([]string, error) {
	if !backupMu.TryLock() {
		return nil, common.NewError("a database backup or restore is already running")
	}
	defer backupMu.Unlock()

	// Check if the file is a SQLite database
	isValidDb, err := IsSQLiteDB(file)
	if err != nil {
		return nil, common.NewErrorf("Error checking db file format: %v", err)
	}
	if !isValidDb {
		return nil, common.NewError("Invalid db file format")
	}

	// Reset the file reader to the beginning
	if _, err = file.Seek(0, 0); err != nil {
		return nil, common.NewErrorf("Error resetting file reader: %v", err)
	}

	dbPath := config.GetDBPath()
	// Keep the upload and its SQLite sidecars isolated until validation
	// finishes. The directory is on the same filesystem as the live file.
	dir, err := os.MkdirTemp(filepath.Dir(dbPath), ".s-ui-import-*")
	if err != nil {
		return nil, fmt.Errorf("creating restore directory: %w", err)
	}
	defer os.RemoveAll(dir)
	tempPath := filepath.Join(dir, "upload.db")
	tempFile, err := os.OpenFile(tempPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return nil, fmt.Errorf("creating temporary database: %w", err)
	}
	if _, err = io.Copy(tempFile, file); err == nil {
		err = tempFile.Sync()
	}
	if closeErr := tempFile.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, fmt.Errorf("saving uploaded database: %w", err)
	}

	// The header check above passes for any SQLite file at all, including a
	// browser profile. Importing one of those replaces the live database and
	// then crashes the migration, into a systemd restart loop.
	if err = validateImport(tempPath); err != nil {
		return nil, err
	}

	cleared, err := clearUnusableTLS(tempPath)
	if err != nil {
		return nil, err
	}

	// TRUNCATE can report a busy reader in its result row without a SQL
	// error. Never discard WAL pages that did not reach the original file.
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	var busy, frames, copied int
	if err := db.Raw("PRAGMA wal_checkpoint(TRUNCATE)").Row().Scan(&busy, &frames, &copied); err != nil {
		return nil, fmt.Errorf("checkpointing current database: %w", err)
	}
	if busy != 0 || frames != copied {
		return nil, fmt.Errorf("database checkpoint incomplete, retry restore when the database is idle")
	}

	// Reserve a unique name even for several restores in the same second.
	pattern := filepath.Base(dbPath) + ".backup-" + time.Now().Format("20060102-150405") + "-*"
	fallback, err := os.CreateTemp(filepath.Dir(dbPath), pattern)
	if err != nil {
		return nil, fmt.Errorf("reserving database fallback: %w", err)
	}
	fallbackPath := fallback.Name()
	if err = fallback.Close(); err != nil {
		os.Remove(fallbackPath)
		return nil, err
	}
	if err = pool.Close(); err == nil {
		// A concurrent writer may have committed between checkpoint and close.
		// The last SQLite connection normally removes both files itself.
		for _, suffix := range []string{"-wal", "-shm", "-journal"} {
			if _, statErr := os.Stat(dbPath + suffix); !os.IsNotExist(statErr) {
				err = fmt.Errorf("database sidecar %s still present or inaccessible, retry when idle", suffix)
				break
			}
		}
	}
	if err == nil {
		err = os.Rename(dbPath, fallbackPath)
	}
	if err != nil {
		os.Remove(fallbackPath)
		reopen(dbPath)
		return nil, fmt.Errorf("backing up current database: %w", err)
	}

	if err = os.Rename(tempPath, dbPath); err != nil {
		if errRename := os.Rename(fallbackPath, dbPath); errRename != nil {
			return nil, common.NewErrorf("Error moving db file and restoring fallback: %v", errRename)
		}
		reopen(dbPath)
		return nil, common.NewErrorf("Error moving db file: %v", err)
	}

	if err = migration.MigrateDb(); err != nil {
		restoreFallback(dbPath, fallbackPath)
		return nil, common.NewErrorf("Error migrating db: %v", err)
	}
	if err = InitDB(dbPath); err != nil {
		if db != nil {
			if failed, openErr := db.DB(); openErr == nil {
				_ = failed.Close()
			}
		}
		restoreFallback(dbPath, fallbackPath)
		return nil, common.NewErrorf("Error initialising imported db: %v", err)
	}

	logger.Info("database imported; previous database kept at ", fallbackPath)
	return cleared, nil
}

// validateImport rejects a SQLite file that is not an s-ui database, before it
// can replace the live one.
func validateImport(path string) error {
	candidate, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		return common.NewErrorf("Error checking db: %v", err)
	}
	defer func() {
		if sqlDB, e := candidate.DB(); e == nil {
			_ = sqlDB.Close()
		}
	}()

	// settings carries the schema version and session secret; without clients
	// and inbounds it is not a panel backup whatever else it holds.
	for _, required := range []string{"settings", "clients", "inbounds"} {
		if !candidate.Migrator().HasTable(required) {
			return common.NewErrorf("Not an s-ui database: table %q is missing", required)
		}
	}

	// The file parses and carries the expected tables, but its pages may still
	// be corrupt: quick_check is the cheap integrity scan (a full
	// integrity_check re-validates every index entry, which an upload is not
	// worth while the panel waits on the answer).
	var integrityResult string
	if err := candidate.Raw("PRAGMA quick_check").Scan(&integrityResult).Error; err != nil {
		return common.NewErrorf("Error checking db integrity: %v", err)
	}
	if integrityResult != "ok" {
		return common.NewErrorf("Database integrity check failed: %s", integrityResult)
	}
	return nil
}

// tlsPairs are the certificate/key settings the web and sub servers load when
// they start.
var tlsPairs = [][2]string{
	{"webCertFile", "webKeyFile"},
	{"subCertFile", "subKeyFile"},
}

// clearUnusableTLS empties every certificate/key pair in the database at path
// that this server cannot load, and returns the keys it emptied. A backup
// carries the paths of the server it was taken on; restored elsewhere, they
// stopped the panel at the restart that follows the import, with nothing left
// to reach it through and fix them (#1374). A half-set pair is cleared too: the
// servers refuse to start on one of those just the same.
func clearUnusableTLS(path string) ([]string, error) {
	candidate, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		return nil, common.NewErrorf("Error checking db: %v", err)
	}
	defer func() {
		if sqlDB, e := candidate.DB(); e == nil {
			_ = sqlDB.Close()
		}
	}()

	var cleared []string
	for _, pair := range tlsPairs {
		var values [2]string
		for i, key := range pair {
			var row model.Setting
			if err := candidate.Where("key = ?", key).Limit(1).Find(&row).Error; err != nil {
				return nil, common.NewErrorf("Error reading %s: %v", key, err)
			}
			values[i] = row.Value
		}
		if values[0] == "" && values[1] == "" {
			continue
		}
		if values[0] != "" && values[1] != "" {
			_, loadErr := tls.LoadX509KeyPair(values[0], values[1])
			if loadErr == nil {
				continue
			}
			logger.Warning("import: clearing ", pair[0], " and ", pair[1], ": ", loadErr)
		} else {
			logger.Warning("import: clearing ", pair[0], " and ", pair[1], ": only one of the pair is set")
		}
		if err := candidate.Model(&model.Setting{}).Where("key IN ?", pair[:]).Update("value", "").Error; err != nil {
			return nil, common.NewErrorf("Error clearing %s and %s: %v", pair[0], pair[1], err)
		}
		cleared = append(cleared, pair[0], pair[1])
	}
	return cleared, nil
}

// removeSidecars drops the -wal and -shm files belonging to path; they describe
// the database being replaced, not the one taking its place.
func removeSidecars(path string) {
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !os.IsNotExist(err) {
			logger.Warning("unable to remove ", path+suffix, ": ", err)
		}
	}
}

// reopen restores the connection pool after an import gave up.
func reopen(path string) {
	if err := InitDB(path); err != nil {
		logger.Error("unable to reopen the database after a failed import: ", err)
	}
}

func restoreFallback(dbPath, fallbackPath string) {
	removeSidecars(dbPath)
	if err := os.Rename(fallbackPath, dbPath); err != nil {
		logger.Error("unable to restore the database after a failed import: ", err)
		return
	}
	reopen(dbPath)
}

func IsSQLiteDB(file io.Reader) (bool, error) {
	signature := []byte("SQLite format 3\x00")
	buf := make([]byte, len(signature))
	// ReadFull: a single Read may return short and compare a partial buffer.
	if _, err := io.ReadFull(file, buf); err != nil {
		return false, err
	}
	return bytes.Equal(buf, signature), nil
}

func SendSighup() error {
	// Get the current process
	process, err := os.FindProcess(os.Getpid())
	if err != nil {
		return err
	}

	// Send SIGHUP to the current process
	go func() {
		time.Sleep(3 * time.Second)
		if runtime.GOOS == "windows" {
			err = process.Kill()
		} else {
			err = process.Signal(syscall.SIGHUP)
		}
		if err != nil {
			logger.Error("send signal SIGHUP failed:", err)
		}
	}()
	return nil
}
