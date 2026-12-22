package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/hanyuxin/panel/internal/config"
)

func TestRunCLIMenuAnchorsConfigDir(t *testing.T) {
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = os.Chdir(origWD)
		cliCfgFile = ""
		cliStdin = bufio.NewReader(os.Stdin)
	}()

	cfgDir := t.TempDir()
	otherDir := t.TempDir()
	cfgPath := filepath.Join(cfgDir, "config.yaml")
	raw := "server:\n  listen: :27958\n  entrance: abcd1234\ndata_dir: data\nlog_dir: logs\n"
	if err := os.WriteFile(cfgPath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(otherDir); err != nil {
		t.Fatal(err)
	}

	t.Setenv("CLUPANEL_CONFIG", cfgPath)
	cliCfgFile = ""
	cliStdin = bufio.NewReader(strings.NewReader("0\n"))
	runCLIMenu()

	if cliConfigPath() != cfgPath {
		t.Fatalf("cliConfigPath = %q, want %q", cliConfigPath(), cfgPath)
	}
	cfg, err := config.Load(cliConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(cfgDir, "data"); cfg.DataDir != want {
		t.Fatalf("DataDir = %q, want %q", cfg.DataDir, want)
	}
	if err := cfg.Save(cfg.Path); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(saved), otherDir) {
		t.Fatalf("Save 把调用方 CWD 写进了配置:\n%s", saved)
	}
}
