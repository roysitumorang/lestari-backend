package migrations

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// TestMigrations checks that every migration has a version of its own and a
// description, and that its file is named after both.
func TestMigrations(t *testing.T) {
	var expected []string
	versions := map[int64]string{}
	for _, migration := range Migrations {
		if slugify(migration.Description) == "" {
			t.Errorf("migration %d has no description", migration.Version)
		}
		if other, ok := versions[migration.Version]; ok {
			t.Errorf("%q and %q have the same version, %d", other, migration.Description, migration.Version)
		}
		versions[migration.Version] = migration.Description
		if created := time.Unix(0, migration.Version).UTC(); created.Year() < 2026 {
			t.Errorf("version %d isn't a time in nanoseconds; create the file with make migration", migration.Version)
		}
		if migration.Up == nil {
			t.Errorf("migration %d does nothing", migration.Version)
		}
		if migration.Down == nil {
			t.Errorf("migration %d has no Down", migration.Version)
		}
		expected = append(expected, fmt.Sprintf("%d_%s.go", migration.Version, slugify(migration.Description)))
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file == "migrations.go" || file == "migrations_test.go" {
			continue
		}
		// also finds a file that Go leaves out because of its name, such as
		// 1_add_windows.go
		if !slices.Contains(expected, file) {
			t.Errorf("%s has no migration with that version and description", file)
		}
	}
	for _, file := range expected {
		if !slices.Contains(files, file) {
			t.Errorf("there is no file %s", file)
		}
	}
}

func TestCreateMigrationFile(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("migrations", 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", " _ ", "test", "add_users_test"} {
		if path, err := CreateMigrationFile(name); err == nil {
			t.Errorf("%q created %s", name, path)
		}
	}
	for _, name := range []string{"add_language_to_users", "Add language to users"} {
		path, err := CreateMigrationFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var version int64
		if _, err = fmt.Sscanf(path, "migrations/%d_add_language_to_users.go", &version); err != nil {
			t.Errorf("%q created %s", name, path)
		}
	}
}
