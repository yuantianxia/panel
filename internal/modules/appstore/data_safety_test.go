package appstore

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"cnb.cool/hanyuxin/panel/internal/archive"
)

func dataTestWrite(t *testing.T, p, s string) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte(s), 0600); e != nil {
		t.Fatal(e)
	}
}
func dataTestRead(t *testing.T, p string) string {
	t.Helper()
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func dataTestCopy(src, dst string) error {
	return filepath.Walk(src, func(p string, fi os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		rel, e := filepath.Rel(src, p)
		if e != nil {
			return e
		}
		target := filepath.Join(dst, rel)
		if fi.IsDir() {
			return os.MkdirAll(target, fi.Mode().Perm())
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return e
		}
		return os.WriteFile(target, b, fi.Mode().Perm())
	})
}
func dataTestTar(src, out string) error {
	f, e := os.Create(out)
	if e != nil {
		return e
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	e = filepath.Walk(src, func(p string, fi os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		if fi.IsDir() {
			return nil
		}
		rel, e := filepath.Rel(src, p)
		if e != nil {
			return e
		}
		h, e := tar.FileInfoHeader(fi, "")
		if e != nil {
			return e
		}
		h.Name = filepath.ToSlash(rel)
		if e = tw.WriteHeader(h); e != nil {
			return e
		}
		r, e := os.Open(p)
		if e != nil {
			return e
		}
		_, e = io.Copy(tw, r)
		return errors.Join(e, r.Close())
	})
	return errors.Join(e, tw.Close(), gz.Close(), f.Close())
}

type offlineDocker struct {
	t                                        *testing.T
	m                                        *Module
	config                                   string
	volumes                                  map[string]string
	calls                                    []string
	failUp, failImport, failCopy, failExport bool
	failPull, mirrorPullFails, badContainer  bool
	logsText                                 string
}

func (d *offlineDocker) run(_ string, _ time.Duration, cmd string, args ...string) (string, int, error) {
	d.calls = append(d.calls, cmd+" "+strings.Join(args, " "))
	fail := func(s string) (string, int, error) { return "", 1, errors.New(s) }
	if cmd == "cp" {
		src := filepath.Clean(strings.TrimSuffix(args[1], "/."))
		dst := filepath.Clean(args[2])
		if d.failCopy && strings.Contains(src, "incoming") {
			d.failCopy = false
			dataTestWrite(d.t, filepath.Join(dst, "partial"), "partial")
			return fail("copy injected")
		}
		if e := dataTestCopy(src, dst); e != nil {
			return "", 1, e
		}
		return "", 0, nil
	}
	if cmd != "docker" {
		return fail("unexpected command " + cmd)
	}
	if args[0] == "compose" {
		for _, a := range args {
			switch a {
			case "config":
				return d.config, 0, nil
			case "pull":
				composeFile := ""
				for i, v := range args {
					if v == "-f" && i+1 < len(args) {
						composeFile = args[i+1]
					}
				}
				b, _ := os.ReadFile(composeFile)
				if d.mirrorPullFails && strings.Contains(string(b), "proxy.mirror/") {
					return "Image gitea/act_runner:0.2.13 Error pull access denied for gitea/act_runner, repository does not exist or may require 'docker login'", 1, errors.New("exit status 1")
				}
				if d.failPull {
					return " Image gitea/act-runner:latest Pulling \n Image gitea/act-runner:latest Error pull access denied for gitea/act-runner, repository does not exist or may require 'docker login'\nError response from daemon: pull access denied for gitea/act-runner, repository does not exist or may require 'docker login'", 1, errors.New("exit status 1")
				}
				return "", 0, nil
			case "ps":
				hasFormat := false
				for _, v := range args {
					if v == "--format" {
						hasFormat = true
					}
				}
				if hasFormat {
					if d.badContainer {
						return `[{"Service":"app","Name":"demo-app-1","State":"exited","ExitCode":1,"Status":"Exited (1) 2 seconds ago"}]`, 0, nil
					}
					return `[{"Service":"app","Name":"demo-app-1","State":"running","ExitCode":0,"Status":"Up 5 seconds"}]`, 0, nil
				}
				return "", 0, nil
			case "logs":
				if d.logsText != "" {
					return d.logsText, 0, nil
				}
				return "Error: Runner registered failed: invalid token", 0, nil
			case "stop", "down":
				return "", 0, nil
			case "up":
				if d.failUp {
					d.failUp = false
					dataTestWrite(d.t, filepath.Join(d.m.dir("demo"), "data", "value"), "changed-by-failed-up")
					for _, p := range d.volumes {
						dataTestWrite(d.t, filepath.Join(p, "value"), "changed-by-failed-up")
					}
					return fail("startup injected")
				}
				return "", 0, nil
			}
		}
	}
	if args[0] == "volume" {
		switch args[1] {
		case "inspect":
			if _, ok := d.volumes[args[2]]; !ok {
				return fail("volume missing")
			}
			return "[]", 0, nil
		case "ls":
			names := []string{}
			for n := range d.volumes {
				names = append(names, n)
			}
			sort.Strings(names)
			return strings.Join(names, "\n"), 0, nil
		case "rm":
			delete(d.volumes, args[2])
			return "", 0, nil
		}
	}
	if args[0] == "run" {
		mounts := map[string]string{}
		for i, a := range args {
			if a == "--mount" {
				parts := strings.Split(args[i+1], ",")
				var src, dst string
				for _, p := range parts {
					if strings.HasPrefix(p, "src=") {
						src = strings.TrimPrefix(p, "src=")
					}
					if strings.HasPrefix(p, "dst=") {
						dst = strings.TrimPrefix(p, "dst=")
					}
				}
				mounts[dst] = src
			}
		}
		if source, ok := mounts["/source"]; ok {
			if d.failExport {
				return fail("export injected")
			}
			var file string
			for _, a := range args {
				if strings.HasPrefix(a, "/backup/") {
					file = filepath.Join(mounts["/backup"], strings.TrimPrefix(a, "/backup/"))
				}
			}
			if p, ok := d.volumes[source]; ok {
				if e := dataTestTar(p, file); e != nil {
					return "", 1, e
				}
				return "", 0, nil
			}
			return fail("unknown volume")
		}
		if target, ok := mounts["/target"]; ok {
			p, exists := d.volumes[target]
			if !exists {
				return fail("unknown target")
			}
			if e := os.RemoveAll(p); e != nil {
				return "", 1, e
			}
			if d.failImport {
				d.failImport = false
				dataTestWrite(d.t, filepath.Join(p, "value"), "partial-import")
				return fail("volume import injected")
			}
			if e := archive.UnTarGz(mounts["/volume.tar.gz"], p); e != nil {
				return "", 1, e
			}
			return "", 0, nil
		}
	}
	return fail("unexpected docker args: " + strings.Join(args, " "))
}

func newOfflineDocker(t *testing.T, withVolume bool) (*Module, *offlineDocker) {
	t.Helper()
	prevWaits := composePostStartWaits
	composePostStartWaits = []time.Duration{0}
	t.Cleanup(func() { composePostStartWaits = prevWaits })
	root := t.TempDir()
	m := &Module{dataDir: root}
	d := &offlineDocker{t: t, m: m, volumes: map[string]string{}, config: `{"name":"demo","services":{"app":{}},"volumes":{}}`}
	m.dataCommand = d.run
	dataTestWrite(t, m.composeFile("demo"), "old-compose")
	dataTestWrite(t, filepath.Join(m.dir("demo"), "data", "value"), "A")
	if withVolume {
		d.config = `{"name":"demo","services":{"app":{"volumes":[{"type":"volume","source":"db"}]}},"volumes":{"db":{"name":"custom-db"}}}`
		p := filepath.Join(root, "fake-docker-volume")
		dataTestWrite(t, filepath.Join(p, "value"), "A")
		d.volumes["custom-db"] = p
	}
	return m, d
}
func offlineBackup(t *testing.T, m *Module) string {
	t.Helper()
	root := t.TempDir()
	stage := filepath.Join(root, "stage")
	if _, e := m.stageAppBackup(context.Background(), "demo", stage); e != nil {
		t.Fatal(e)
	}
	out := filepath.Join(root, "demo.tar.gz")
	if e := packAppBackup(context.Background(), stage, out); e != nil {
		t.Fatal(e)
	}
	return out
}

func TestComposeActualVolumeMapping(t *testing.T) {
	for _, tc := range []struct{ name, json, want string }{
		{"project-prefix", `{"name":"myproject","services":{"db":{"volumes":[{"type":"volume","source":"data"}]}},"volumes":{"data":{"name":"myproject_data"}}}`, "myproject_data"},
		{"custom-external", `{"name":"myproject","services":{"db":{"volumes":[{"type":"volume","source":"data"}]}},"volumes":{"data":{"name":"custom-storage","external":true}}}`, "custom-storage"},
		{"no-volumes", `{"name":"myproject","services":{"web":{"volumes":[{"type":"bind","source":"/tmp/data"}]}},"volumes":{}}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, e := composeVolumeMapping([]byte(tc.json))
			if e != nil {
				t.Fatal(e)
			}
			if tc.want == "" {
				if len(v) != 0 {
					t.Fatal(v)
				}
			} else if len(v) != 1 || v[0].Name != tc.want {
				t.Fatal(v)
			}
		})
	}
	for _, bad := range []string{`not-json`, `{"services":{"db":{"volumes":[{"type":"volume","source":"data"}]}},"volumes":{"data":{}}}`, `{"services":{"db":{"volumes":[{"type":"volume"}]}}}`} {
		if _, e := composeVolumeMapping([]byte(bad)); e == nil {
			t.Fatalf("accepted: %s", bad)
		}
	}
}

func TestAppBackupOfflineRoundTripAndRollback(t *testing.T) {
	for _, mode := range []string{"success", "no-volumes", "copy-failure", "volume-failure", "startup-failure"} {
		t.Run(mode, func(t *testing.T) {
			m, d := newOfflineDocker(t, mode != "no-volumes")
			backup := offlineBackup(t, m)
			dataTestWrite(t, filepath.Join(m.dir("demo"), "data", "value"), "B")
			for _, p := range d.volumes {
				dataTestWrite(t, filepath.Join(p, "value"), "B")
				dataTestWrite(t, filepath.Join(p, "new-after-backup"), "remove-on-restore")
			}
			d.failCopy = mode == "copy-failure"
			d.failImport = mode == "volume-failure"
			d.failUp = mode == "startup-failure"
			rollback, e := m.restoreAppBackup(context.Background(), "demo", backup)
			want := "A"
			if strings.HasSuffix(mode, "failure") {
				want = "B"
				if e == nil {
					t.Fatal("failure reported success")
				}
			} else if e != nil {
				t.Fatal(e)
			}
			if got := dataTestRead(t, filepath.Join(m.dir("demo"), "data", "value")); got != want {
				t.Fatalf("bind=%s want %s", got, want)
			}
			for _, p := range d.volumes {
				if got := dataTestRead(t, filepath.Join(p, "value")); got != want {
					t.Fatalf("volume=%s want %s", got, want)
				}
				_, statErr := os.Stat(filepath.Join(p, "new-after-backup"))
				if want == "A" && !os.IsNotExist(statErr) {
					t.Fatal("volume restore overlaid instead of replaced")
				}
				if want == "B" && statErr != nil {
					t.Fatal("rollback lost later files")
				}
			}
			if rollback == "" {
				t.Fatal("no rollback archive")
			}
			unpack := filepath.Join(t.TempDir(), "verify")
			if e := archive.UnTarGz(rollback, unpack); e != nil {
				t.Fatal(e)
			}
			if _, e := m.validateAppBackup(unpack, "demo"); e != nil {
				t.Fatalf("rollback incomplete: %v", e)
			}
		})
	}
}

func TestAppBackupRejectsMissingAndCorruptVolumesBeforeStop(t *testing.T) {
	for _, mode := range []string{"missing-file", "missing-manifest-entry", "checksum", "corrupt-archive", "legacy-layout"} {
		t.Run(mode, func(t *testing.T) {
			m, d := newOfflineDocker(t, true)
			stage := t.TempDir()
			mf, e := m.stageAppBackup(context.Background(), "demo", stage)
			if e != nil {
				t.Fatal(e)
			}
			file := volumeArchive(stage, mf.Volumes[0])
			switch mode {
			case "missing-file":
				if e = os.Remove(file); e != nil {
					t.Fatal(e)
				}
			case "missing-manifest-entry":
				mf.Volumes = nil
			case "checksum":
				dataTestWrite(t, file, "bad")
			case "corrupt-archive":
				dataTestWrite(t, file, "bad")
				mf.Volumes[0].SHA256, e = fileDigest(file)
				if e != nil {
					t.Fatal(e)
				}
			case "legacy-layout":
				if e = os.Remove(filepath.Join(stage, "manifest.json")); e != nil {
					t.Fatal(e)
				}
			}
			if mode != "legacy-layout" {
				b, _ := json.Marshal(mf)
				if e = os.WriteFile(filepath.Join(stage, "manifest.json"), b, 0600); e != nil {
					t.Fatal(e)
				}
			}
			d.calls = nil
			if _, e = m.validateAppBackup(stage, "demo"); e == nil {
				t.Fatal("invalid backup accepted")
			}
			for _, call := range d.calls {
				if strings.Contains(call, " stop") || strings.Contains(call, " run ") {
					t.Fatalf("destructive call before validation: %s", call)
				}
			}
		})
	}
}

func TestMissingActualVolumeNeverExportsNewEmptyVolume(t *testing.T) {
	m, d := newOfflineDocker(t, true)
	delete(d.volumes, "custom-db")
	_, e := m.stageAppBackup(context.Background(), "demo", t.TempDir())
	if e == nil {
		t.Fatal("missing volume accepted")
	}
	for _, c := range d.calls {
		if strings.HasPrefix(c, "docker run") {
			t.Fatal("missing volume mounted (would create an empty volume)")
		}
	}
}

func TestComposeReinstallOfflinePreservesOriginalData(t *testing.T) {
	for _, withVolume := range []bool{false, true} {
		t.Run(fmt.Sprint(withVolume), func(t *testing.T) {
			m, d := newOfflineDocker(t, withVolume)
			oldCompose := dataTestRead(t, m.composeFile("demo"))
			oldValue := dataTestRead(t, filepath.Join(m.dir("demo"), "data", "value"))
			d.failUp = true
			_, e := m.installComposeData("demo", "new-compose")
			if e == nil || !strings.Contains(e.Error(), "安装未完成") {
				t.Fatalf("err=%v", e)
			}
			if got := dataTestRead(t, m.composeFile("demo")); got != oldCompose {
				t.Fatalf("old compose changed: %s", got)
			}
			if got := dataTestRead(t, filepath.Join(m.dir("demo"), "data", "value")); got != oldValue {
				t.Fatalf("old bind data changed: %s", got)
			}
			for _, p := range d.volumes {
				if got := dataTestRead(t, filepath.Join(p, "value")); got != "A" {
					t.Fatalf("old volume changed: %s", got)
				}
			}
		})
	}
}

func TestComposeInstallFailureRemovesOnlyNewDirectory(t *testing.T) {
	m, d := newOfflineDocker(t, false)
	if e := os.RemoveAll(m.dir("demo")); e != nil {
		t.Fatal(e)
	}
	d.failUp = true
	if _, e := m.installComposeData("demo", "new-compose"); e == nil {
		t.Fatal("failure reported success")
	}
	if _, e := os.Stat(m.dir("demo")); !os.IsNotExist(e) {
		t.Fatalf("new directory not cleaned: %v", e)
	}
}

func TestComposeBindGuardAllowsSocketAndReadOnly(t *testing.T) {
	dir := t.TempDir()
	inside := filepath.Join(dir, "data")
	if e := os.MkdirAll(inside, 0o755); e != nil {
		t.Fatal(e)
	}
	vols := []composeServiceVolume{
		{Type: "bind", Source: "/etc/localtime", ReadOnly: true},
		{Type: "bind", Source: inside},
		{Type: "volume", Source: "data"},
	}
	if runtime.GOOS != "windows" {
		sock := filepath.Join(t.TempDir(), "docker.sock")
		ln, err := net.Listen("unix", sock)
		if err != nil {
			t.Skipf("unix socket unavailable: %v", err)
		}
		// Close() 默认 unlink socket 文件，validateComposeBinds 会因此拒判；
		// 保持监听到测试结束（也贴近真实 docker.sock 常驻形态）。
		t.Cleanup(func() { _ = ln.Close() })
		vols = append([]composeServiceVolume{{Type: "bind", Source: sock}}, vols...)
	}
	cfg := resolvedCompose{Services: map[string]struct {
		Volumes []composeServiceVolume `json:"volumes"`
	}{
		"app": {Volumes: vols},
	}}
	if e := validateComposeBinds(dir, cfg); e != nil {
		t.Fatalf("socket/read-only/instance binds must pass: %v", e)
	}
	svc := cfg.Services["app"]
	svc.Volumes = append(svc.Volumes,
		composeServiceVolume{Type: "bind", Source: filepath.Join(filepath.Dir(dir), "outside")})
	cfg.Services["app"] = svc
	if e := validateComposeBinds(dir, cfg); e == nil || !strings.Contains(e.Error(), "不支持自动安全回滚") {
		t.Fatalf("writable external bind must fail: %v", e)
	}
}

func TestComposeFreshInstallFailureMessageAndPullPreflight(t *testing.T) {
	m, d := newOfflineDocker(t, false)
	if err := os.RemoveAll(m.dir("demo")); err != nil {
		t.Fatal(err)
	}
	d.failPull = true
	_, err := m.installComposeData("demo", "services:\n  app:\n    image: gitea/act-runner:latest\n")
	if err == nil || !strings.Contains(err.Error(), "镜像拉取失败") || strings.Contains(err.Error(), "exit status 1") {
		t.Fatalf("unexpected pull error: %v", err)
	}
	if _, statErr := os.Stat(m.dir("demo")); !os.IsNotExist(statErr) {
		t.Fatalf("fresh dir must not exist after pull preflight failure: %v", statErr)
	}
	for _, c := range d.calls {
		if strings.Contains(c, " up ") {
			t.Fatalf("up must not run when pull fails: %v", d.calls)
		}
	}

	// 全新目录在 up 失败时，提示本次已清理而不是误导性的「原配置和数据已保留」。
	d.failPull = false
	d.failUp = true
	_, err = m.installComposeData("demo", "services:\n  app:\n    image: gitea/act_runner:0.2.13\n")
	if err == nil || !strings.Contains(err.Error(), "已清理本次创建的容器与文件") || strings.Contains(err.Error(), "原配置和数据已保留") {
		t.Fatalf("fresh rollback message inaccurate: %v", err)
	}
}

func TestComposeSaveUpdatesExistingAndRestoresOnFailure(t *testing.T) {
	content := "services:\n  app:\n    image: mysql:8\n"
	config := `{"name":"demo","services":{"app":{}},"volumes":{}}`

	m, d := newOfflineDocker(t, false)
	d.config = config
	fallback, err := m.saveComposeAndUp("demo", content, content, false)
	if err != nil || fallback {
		t.Fatalf("save existing Compose failed, fallback=%v err=%v", fallback, err)
	}
	if got := dataTestRead(t, m.composeFile("demo")); got != content {
		t.Fatalf("saved Compose = %q, want %q", got, content)
	}

	m, d = newOfflineDocker(t, false)
	d.config = config
	d.failUp = true
	_, err = m.saveComposeAndUp("demo", content, content, false)
	if err == nil || !strings.Contains(err.Error(), "已恢复旧配置") {
		t.Fatalf("failed update should report rollback, got %v", err)
	}
	if got := dataTestRead(t, m.composeFile("demo")); got != "old-compose" {
		t.Fatalf("failed update replaced prior Compose file: %q", got)
	}
	if !strings.Contains(strings.Join(d.calls, "\n"), "compose --project-directory") {
		t.Fatalf("expected Compose update and rollback calls, got %v", d.calls)
	}
}

func TestComposeSaveMirrorFallbackPersistsOfficialConfig(t *testing.T) {
	m, d := newOfflineDocker(t, false)
	d.config = `{"name":"demo","services":{"app":{}},"volumes":{}}`
	d.mirrorPullFails = true
	official := "services:\n  app:\n    image: mysql:8\n"
	mirrored := applyDockerMirror(official, "proxy.mirror")
	fallback, err := m.saveComposeAndUp("demo", mirrored, official, true)
	if err != nil || !fallback {
		t.Fatalf("expected official fallback, fallback=%v err=%v", fallback, err)
	}
	if got := dataTestRead(t, m.composeFile("demo")); got != official {
		t.Fatalf("official fallback should persist official image references, got %q", got)
	}
}

func TestComposeStartUsesCurrentEgressForPreviouslyMirroredConfig(t *testing.T) {
	oldRegionCheck := regionCNForMirror
	regionCNForMirror = func() bool { return false }
	t.Cleanup(func() { regionCNForMirror = oldRegionCheck })

	m, d := newOfflineDocker(t, false)
	dataTestWrite(t, m.composeFile("demo"), "services:\n  app:\n    image: docker.m.daocloud.io/library/mysql:8\n")
	var observedConfig string
	run := m.dataCommand
	m.dataCommand = func(task string, timeout time.Duration, cmd string, args ...string) (string, int, error) {
		for _, arg := range args {
			if arg == "up" {
				for j := 0; j+1 < len(args); j++ {
					if args[j] == "-f" {
						observedConfig = dataTestRead(t, args[j+1])
						break
					}
				}
				break
			}
		}
		return run(task, timeout, cmd, args...)
	}

	_, code, err, sourceNote := m.composeUpWithAutoSource("demo")
	if err != nil || code != 0 {
		t.Fatalf("start failed: code=%d err=%v calls=%v", code, err, d.calls)
	}
	if strings.Contains(observedConfig, "docker.m.daocloud.io") || !strings.Contains(observedConfig, "image: library/mysql:8") {
		t.Fatalf("overseas start did not normalize the prior mirror: %q", observedConfig)
	}
	if !strings.Contains(sourceNote, "海外") && !strings.Contains(sourceNote, "官方") {
		t.Fatalf("unexpected source note: %q", sourceNote)
	}
}

func TestComposeMirrorPullFallbackToOfficial(t *testing.T) {
	m, d := newOfflineDocker(t, false)
	d.mirrorPullFails = true
	tpl := &Template{Key: "demo", Kind: "compose", Gen: func(p map[string]string) (string, error) {
		return "services:\n  app:\n    image: gitea/act_runner:0.2.13\n    volumes:\n      - ./data:/data\n", nil
	}}
	s, err := m.installCompose(tpl, "demo", map[string]string{}, MirrorDef{ID: "m1", Name: "测试加速", Docker: "proxy.mirror"})
	if err != nil {
		t.Fatalf("expected fallback success, got %v", err)
	}
	if !strings.Contains(s, "回退官方直连") {
		t.Fatalf("fallback not mentioned in status: %s", s)
	}
	content := dataTestRead(t, m.composeFile("demo"))
	if strings.Contains(content, "proxy.mirror/") {
		t.Fatalf("compose must use official image after fallback: %s", content)
	}
}

func TestComposeVerifyCatchesExitedContainerAndRollsBack(t *testing.T) {
	m, d := newOfflineDocker(t, true)
	d.badContainer = true
	d.logsText = "FATAL: invalid registration token"
	oldValue := dataTestRead(t, filepath.Join(m.dir("demo"), "data", "value"))
	_, err := m.installComposeData("demo", "new-compose")
	if err == nil || !strings.Contains(err.Error(), "FATAL: invalid registration token") || !strings.Contains(err.Error(), "已恢复原配置和数据") {
		t.Fatalf("expected verify rollback with logs, got %v", err)
	}
	if got := dataTestRead(t, filepath.Join(m.dir("demo"), "data", "value")); got != oldValue {
		t.Fatalf("old bind data not restored: %s", got)
	}
}

func TestComposeParamAndImageNormalization(t *testing.T) {
	if got := normalizeComposeImages("image: gitea/act-runner:latest"); !strings.Contains(got, "gitea/act_runner:latest") {
		t.Fatalf("image normalization failed: %s", got)
	}
	imageFixCases := []struct{ in, want string }{
		{"    image: ghcr.io/corentin-th/it-tools:latest", "    image: ghcr.io/corentinth/it-tools:latest"},
		{"    image: ghcr.io/umami-software/umami:postgresql", "    image: ghcr.io/umami-software/umami:postgresql-latest"},
		{"    image: kareadita/kavita:latest", "    image: jvmilazz0/kavita:latest"},
		{"    image: hedgedoc/hedgedoc:latest", "    image: quay.io/hedgedoc/hedgedoc:latest"},
		{"    image: sftpgo/sftpgo-alpine:latest", "    image: drakkan/sftpgo:alpine"},
		{"    image: \"gchq/cyberchef:latest\"\n    ports:\n      - \"{{port}}:80\"", "    image: \"ghcr.io/gchq/cyberchef:latest\"\n    ports:\n      - \"{{port}}:8080\""},
		{"    image: ghcr.io/librespeed/librespeed:latest\n    ports:\n      - \"{{port}}:80\"", "    image: ghcr.io/librespeed/speedtest:latest\n    ports:\n      - \"{{port}}:8080\""},
		{"    image: ghcr.io/umami-software/umami:postgresql-latest", "    image: ghcr.io/umami-software/umami:postgresql-latest"},
		{"    image: quay.io/hedgedoc/hedgedoc:latest\n    ports:\n      - \"{{port}}:3000\"", "    image: quay.io/hedgedoc/hedgedoc:latest\n    ports:\n      - \"{{port}}:3000\""},
	}
	for _, tc := range imageFixCases {
		got := normalizeComposeImages(tc.in)
		if got != tc.want {
			t.Fatalf("image normalization got %q, want %q", got, tc.want)
		}
		if again := normalizeComposeImages(got); again != got {
			t.Fatalf("image normalization not idempotent: %q -> %q", got, again)
		}
	}
	params := []Param{
		{Key: "port", Label: "端口", Def: "3000", Required: true},
		{Key: "token", Label: "注册令牌", Required: true},
	}
	if _, err := normalizeComposeParams(params, map[string]string{}); err == nil || !strings.Contains(err.Error(), "注册令牌") {
		t.Fatalf("expected required token error, got %v", err)
	}
	p, err := normalizeComposeParams(params, map[string]string{"token": "abc"})
	if err != nil || p["port"] != "3000" {
		t.Fatalf("default fill failed: %v %v", p, err)
	}
}

func TestMysqlArch5xVersionsMatchPublishedSchema2Tags(t *testing.T) {
	mysqlArchCache.mu.Lock()
	mysqlArchCache.versions = nil
	mysqlArchCache.mu.Unlock()
	got := mysqlArch5xVersions()
	if len(got) != 66 {
		t.Fatalf("expected 66 pullable 5.x tags, got %d", len(got))
	}
	seen := map[string]bool{}
	for _, v := range got {
		seen[v.Version] = true
	}
	for _, ok := range []string{"5.7.13", "5.7.44", "5.6.31", "5.6.51", "5.5.50", "5.5.62"} {
		if !seen[ok] {
			t.Fatalf("missing expected tag %s", ok)
		}
	}
	for _, bad := range []string{"5.7.9", "5.7.12", "5.6.5", "5.6.17", "5.6.30", "5.5.8", "5.5.49"} {
		if seen[bad] {
			t.Fatalf("unpullable tag %s should not be listed", bad)
		}
	}
}

func TestVerifyComposeWaitsForStartingHealthcheck(t *testing.T) {
	prevWaits := composePostStartWaits
	prevInt := composeHealthPollInterval
	composePostStartWaits = []time.Duration{0}
	composeHealthPollInterval = 0
	t.Cleanup(func() {
		composePostStartWaits = prevWaits
		composeHealthPollInterval = prevInt
	})

	calls := 0
	m := &Module{dataDir: t.TempDir()}
	m.dataCommand = func(_ string, _ time.Duration, cmd string, args ...string) (string, int, error) {
		for _, a := range args {
			if a == "logs" {
				return "level=error msg=\"register failed: invalid token\"", 0, nil
			}
		}
		calls++
		health := "starting"
		if calls >= 3 {
			health = "unhealthy"
		}
		return `[{"Service":"runner","State":"running","Health":"` + health + `","ExitCode":0}]`, 0, nil
	}
	err := verifyComposeContainers(m, t.TempDir(), "docker-compose.yml", []string{"runner"})
	if err == nil || !strings.Contains(err.Error(), "unhealthy") || !strings.Contains(err.Error(), "register failed: invalid token") {
		t.Fatalf("expected unhealthy rollback after starting grace, got %v", err)
	}
	if calls < 3 {
		t.Fatalf("must keep polling while health is starting, calls=%d", calls)
	}
}
