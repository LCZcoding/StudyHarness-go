package dbschema

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
)

//go:embed migrations/*.sql
var scripts embed.FS

var migrationName = regexp.MustCompile(`^[0-9]{4}_[a-z0-9_]+\.sql$`)

// Migrate runs the ordered V4+ upgrades before HTTP starts. All pending scripts
// and their receipts share one transaction. Scripts must not commit individually.
func Migrate(ctx context.Context, db *sql.DB) error {
	files, err := scripts.ReadDir("migrations")
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SET LOCAL lock_timeout = '5s';
        SELECT pg_advisory_xact_lock(834120122, 1);
        SELECT document_id FROM t_knowledge_item LIMIT 0;
        CREATE TABLE IF NOT EXISTS t_schema_migration (
            version integer PRIMARY KEY,
            filename text NOT NULL,
            checksum text NOT NULL,
            applied_at timestamptz NOT NULL DEFAULT now()
        )`); err != nil {
		return fmt.Errorf("lock and check V4 baseline: %w", err)
	}

	var applied []string
	for i, file := range files {
		name := file.Name()
		version := 5 + i
		if !migrationName.MatchString(name) || !strings.HasPrefix(name, fmt.Sprintf("%04d_", version)) {
			return fmt.Errorf("expected migration %04d, found %q", version, name)
		}
		raw, err := scripts.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		script := strings.ReplaceAll(string(raw), "\r\n", "\n")
		checksum := fmt.Sprintf("%x", sha256.Sum256([]byte(script)))
		var previous, digest string
		err = tx.QueryRowContext(ctx, "SELECT filename,checksum FROM t_schema_migration WHERE version=$1", version).Scan(&previous, &digest)
		if err == nil {
			if previous != name || checksum != digest {
				return fmt.Errorf("migration %s differs from applied revision", name)
			}
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		if _, err = tx.ExecContext(ctx, script); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO t_schema_migration(version,filename,checksum) VALUES($1,$2,$3)", version, name, checksum); err != nil {
			return err
		}
		applied = append(applied, name)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	slog.Info("Database migrations complete", "applied", applied, "version", len(files)+4)
	return nil
}
