package main

import (
	"context"
	"testing"

	dbschema "github.com/LCZcoding/StudyHarness-go/db"
	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

func TestReleaseMigrationWithoutInit(t *testing.T) {
	old := releaseMigrations
	t.Cleanup(func() { releaseMigrations = old })
	db := accountTestDB(t)
	app := &platform.App{DB: db}
	ctx := context.Background()
	// Only modify the isolated fixture created by accountTestDB.
	if _, err := db.Exec(dbschema.Schema + `
        ALTER TABLE t_message DROP COLUMN note_saved, DROP COLUMN note_title,
            DROP COLUMN note_content, DROP COLUMN note_folder_id;
        DROP TABLE t_note_folder;`); err != nil {
		t.Fatal(err)
	}
	releaseMigrations = ""
	if err := initialize(ctx, app, false); err != nil {
		t.Fatal(err)
	}
	var absent bool
	if err := db.QueryRow("SELECT to_regclass('t_note_folder') IS NULL").Scan(&absent); err != nil || !absent {
		t.Fatal("local initialization disabled", err)
	}
	releaseMigrations = "enabled"
	for i := 0; i < 2; i++ {
		if err := initialize(ctx, app, false); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM t_schema_migration WHERE version=5").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if _, err := db.Exec("UPDATE t_schema_migration SET checksum='changed' WHERE version=5"); err != nil {
		t.Fatal(err)
	}
	if err := initialize(ctx, app, false); err == nil {
		t.Fatal("changed migration did not stop startup")
	}
}

func TestReleaseMigrationFailureRollsBack(t *testing.T) {
	db := accountTestDB(t)
	if _, err := db.Exec(dbschema.Schema + `
        ALTER TABLE t_message DROP COLUMN note_title, DROP COLUMN note_folder_id;
        DROP TABLE t_note_folder;`); err != nil {
		t.Fatal(err)
	}
	if err := dbschema.Migrate(context.Background(), db); err == nil {
		t.Fatal("expected incomplete schema to fail")
	}
	var rolledBack bool
	if err := db.QueryRow("SELECT to_regclass('t_note_folder') IS NULL AND to_regclass('t_schema_migration') IS NULL").Scan(&rolledBack); err != nil || !rolledBack {
		t.Fatal("partial migration", err)
	}
}
