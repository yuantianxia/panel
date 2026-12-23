package dbbackup

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	for _, s := range []string{"db-mysql-demo-20261215-010203.sql.gz", "db-mysql-demo-20261215-010203-1.sql.gz", "db-pg-test_1-20261215-010203-task7-10.sql.gz"} {
		if _, ok := Parse(s); !ok {
			t.Errorf("rejected %s", s)
		}
	}
	for _, s := range []string{"db-pg-test-20261215-010203.sql.gz.tmp", "db-pg-test-20261315-010203.sql.gz", "../db-pg-test-20261215-010203.sql.gz", "db-pg-test-20261215-010203-task0.sql.gz", "db-lg-test-20261215-010203.sql.gz", "bad.sql.gz"} {
		if _, ok := Parse(s); ok {
			t.Errorf("accepted %s", s)
		}
	}
}

func TestMysqlDumpScript(t *testing.T) {
	s := mysqlDumpScript("127.0.0.1", 3306, "root", "p'w", "shop", "/tmp/x.sql.gz", true)
	if !strings.Contains(s, `--set-gtid-purged=OFF`) || !strings.Contains(s, `--no-tablespaces`) || !strings.Contains(s, "--databases 'shop'") {
		t.Fatalf("missing capability flags in script: %s", s)
	}
	if !strings.Contains(s, "export MYSQL_PWD='p'\\''w'") {
		t.Fatalf("password not shell-quoted: %s", s)
	}
	exp := mysqlDumpScript("127.0.0.1", 3306, "root", "p'w", "shop", "/tmp/x.sql.gz", false)
	if strings.Contains(exp, "--databases") || !strings.Contains(exp, "$TSPACE_OPT 'shop'") {
		t.Fatalf("export script must not include CREATE DATABASE/USE: %s", exp)
	}
}

func writeDump(_ context.Context, path string) error {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write([]byte("SELECT 1;")); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0600)
}

func TestConcurrentPublishAndRetention(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 15, 1, 2, 3, 0, time.UTC)
	ctx := context.Background()
	var wg sync.WaitGroup
	for _, id := range []uint{0, 0, 7, 8} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := publish(ctx, dir, Request{Engine: "pg", Database: "demo", TaskID: id, Keep: 1}, now, writeDump)
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	for range 4 {
		f, err := publish(ctx, dir, Request{Engine: "pg", Database: "demo", TaskID: 7, Keep: 1}, now, writeDump)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = os.Stat(filepath.Join(dir, f.Name)); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 4 {
		t.Fatalf("%v %v", entries, err)
	}
	counts := map[uint]int{}
	for _, e := range entries {
		f, ok := Parse(e.Name())
		if !ok {
			t.Fatal(e.Name())
		}
		if _, err := verify(ctx, filepath.Join(dir, e.Name())); err != nil {
			t.Error(err)
		}
		counts[f.TaskID]++
	}
	if counts[0] != 2 || counts[7] != 1 || counts[8] != 1 {
		t.Fatal(counts)
	}
}

func TestRejectIncompletePublish(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	r := Request{Engine: "mysql", Database: "demo", TaskID: 5, Keep: 1}
	f, err := publish(context.Background(), dir, r, now, writeDump)
	if err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"cancel", "disk", "gzip"} {
		ctx, cancel := context.WithCancel(context.Background())
		_, err := publish(ctx, dir, r, now, func(ctx context.Context, path string) error {
			if err := writeDump(ctx, path); err != nil {
				return err
			}
			switch stage {
			case "cancel":
				cancel()
			case "disk":
				return errors.New("disk full")
			case "gzip":
				return os.Truncate(path, f.Size-4)
			}
			return nil
		})
		cancel()
		if err == nil {
			t.Fatal(stage)
		}
		entries, e := os.ReadDir(dir)
		if e != nil || len(entries) != 1 || entries[0].Name() != f.Name {
			t.Fatalf("%s %v %v", stage, entries, e)
		}
	}
}
