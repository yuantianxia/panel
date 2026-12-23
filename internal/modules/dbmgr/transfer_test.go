package dbmgr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanExportDir(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := cleanExportDir("", dataDir)
	if err != nil {
		t.Fatalf("default dir should be valid: %v", err)
	}
	if !strings.HasSuffix(filepath.ToSlash(got), "backups/clupanel") {
		t.Fatalf("unexpected default export dir: %s", got)
	}
	for _, bad := range []string{"relative/dir", "/", "a\nb"} {
		if _, err := cleanExportDir(bad, dataDir); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
	if _, err := cleanExportDir(filepath.Join(dataDir, "exports"), dataDir); err == nil {
		t.Fatal("export dir inside panel dataDir must be rejected")
	}
	external := filepath.Join(t.TempDir(), "exports")
	got, err = cleanExportDir(external, dataDir)
	if err != nil || got != filepath.Clean(external) {
		t.Fatalf("external dir rejected: got=%s err=%v", got, err)
	}
}

func TestSQLImportScriptsAndNames(t *testing.T) {
	if !isSQLFileName("a.sql") || !isSQLFileName("b.SQL.GZ") || isSQLFileName("dump.gz") || isSQLFileName("script.sh") {
		t.Fatal("isSQLFileName mismatch")
	}
	pw := "p'a$(id)"
	mySQL := mysqlImportScript("/tmp/x.sql", "127.0.0.1", 3306, "root", pw, "db1")
	if !strings.Contains(mySQL, "set -o pipefail") || !strings.Contains(mySQL, "cat -- '/tmp/x.sql'") || !strings.Contains(mySQL, "--default-character-set=utf8mb4") || !strings.Contains(mySQL, "sed -e '/^USE /d' -e '/^CREATE DATABASE /d'") {
		t.Fatalf("mysql plain sql script unexpected:\n%s", mySQL)
	}
	myGz := mysqlImportScript("/tmp/x.sql.gz", "127.0.0.1", 3306, "root", pw, "db1")
	if !strings.Contains(myGz, "gunzip -c -- '/tmp/x.sql.gz'") {
		t.Fatalf("mysql gz script unexpected:\n%s", myGz)
	}
	pgSQL := postgresImportScript("/tmp/y.sql", "127.0.0.1", 5432, "postgres", pw, "disable", "db2")
	catIdx := strings.Index(pgSQL, "cat --")
	psqlIdx := strings.Index(pgSQL, "psql -X")
	if catIdx < 0 || psqlIdx < 0 || catIdx > psqlIdx || !strings.Contains(pgSQL, "--single-transaction") || !strings.Contains(pgSQL, "--set=ON_ERROR_STOP=1") {
		t.Fatalf("postgres script must stage sql before psql transaction:\n%s", pgSQL)
	}
	if !strings.Contains(postgresImportScript("/tmp/y.sql.gz", "h", 5432, "u", "p", "disable", "d"), "gunzip -c -- '/tmp/y.sql.gz'") {
		t.Fatal("postgres gz script must use gunzip")
	}
}
