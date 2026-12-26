package appstore

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func testDiskManager(t *testing.T, blocks []diskBlock) *diskManager {
	t.Helper()
	dir := t.TempDir()
	manager := &diskManager{fstabPath: filepath.Join(dir, "fstab"), sysRoot: filepath.Join(dir, "sys"), swapPath: filepath.Join(dir, "swaps")}
	for path, content := range map[string]string{manager.fstabPath: "# retained\n", manager.swapPath: "Filename Type Size Used Priority\n"} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	manager.readDir = func(string) ([]os.DirEntry, error) { return []os.DirEntry{}, nil }
	raw, err := json.Marshal(map[string]any{"blockdevices": blocks})
	if err != nil {
		t.Fatal(err)
	}
	manager.run = func(name string, args ...string) (string, int, error) {
		if name == "lsblk" {
			return string(raw), 0, nil
		}
		return "", 0, fmt.Errorf("unexpected command: %s %v", name, args)
	}
	return manager
}

func testDiskBlock(name string) diskBlock {
	return diskBlock{Name: name, Type: "disk", Size: json.Number("107374182400"), Filesystem: "ext4", UUID: "1111-2222", MajorMinor: "8:16", Mountpoints: []*string{nil}}
}

func TestDiskDetectionSafety(t *testing.T) {
	for _, name := range []string{"available", "system", "partitioned", "mounted", "readonly", "swap", "holder", "empty", "unsupported", "invalid-uuid", "duplicate-uuid", "missing-holder-probe"} {
		t.Run(name, func(t *testing.T) {
			block := testDiskBlock("/dev/vdb")
			blocks := []diskBlock{block}
			switch name {
			case "system":
				root := "/"
				child := testDiskBlock("/dev/vdb1")
				child.Type, child.MajorMinor, child.UUID, child.Mountpoints = "part", "8:17", "root-uuid", []*string{&root}
				blocks[0].Children = []diskBlock{child}
			case "partitioned":
				child := testDiskBlock("/dev/vdb1")
				child.Type, child.MajorMinor, child.UUID = "part", "8:17", "part-uuid"
				blocks[0].Children = []diskBlock{child}
			case "mounted":
				point := "/data"
				blocks[0].Mountpoints = []*string{&point}
			case "readonly":
				blocks[0].ReadOnly = true
			case "swap":
				blocks[0].Filesystem = "swap"
			case "empty":
				blocks[0].Filesystem = ""
			case "unsupported":
				blocks[0].Filesystem = "LVM2_member"
			case "invalid-uuid":
				blocks[0].UUID = "uuid\n/dev/other /data ext4 defaults 0 0"
			case "duplicate-uuid":
				other := testDiskBlock("/dev/vdc")
				other.MajorMinor = "8:32"
				blocks = append(blocks, other)
			}
			manager := testDiskManager(t, blocks)
			if name == "holder" {
				holders := t.TempDir()
				if err := os.WriteFile(filepath.Join(holders, "dm-0"), nil, 0600); err != nil {
					t.Fatal(err)
				}
				manager.readDir = func(string) ([]os.DirEntry, error) { return os.ReadDir(holders) }
			}
			if name == "missing-holder-probe" {
				manager.readDir = func(string) ([]os.DirEntry, error) { return nil, os.ErrNotExist }
			}
			devices, err := manager.collect()
			if err != nil {
				t.Fatal(err)
			}
			if (devices[0].Reason == "") != (name == "available") {
				t.Fatalf("unexpected eligibility: %+v", devices)
			}
			if name == "system" && (!devices[0].System || !devices[1].System) {
				t.Fatalf("system disk tree not protected: %+v", devices)
			}
			if name == "partitioned" && devices[1].Reason != "" {
				t.Fatalf("data partition should be available: %+v", devices)
			}
		})
	}
}

func TestDiskFstabAndTargetSafety(t *testing.T) {
	for _, target := range []string{"/", "/etc", "/etc/data", "/boot/efi", "/var/lib/data", "/proc/data", "/data/../etc", "/data/", "//data", "/data with space", "/data\nUUID=injected"} {
		if validateDiskTarget(target) == nil {
			t.Fatalf("accepted unsafe target: %q", target)
		}
	}
	for _, target := range []string{"/data", "/mnt/storage", "/mnt/disk-1.data"} {
		if err := validateDiskTarget(target); err != nil {
			t.Fatalf("rejected target %s: %v", target, err)
		}
	}
	device := diskDevice{Name: "/dev/vdb", UUID: "data-uuid", Filesystem: "ext4"}
	req := diskMountRequest{Target: "/data", Persistent: true}
	raw := []byte("# preserve\nUUID=root / ext4 defaults 0 1\n")
	staged, err := stageDiskFstab(raw, nil, device, req, "defaults,nofail")
	if err != nil || !strings.HasPrefix(string(staged), string(raw)) || !strings.Contains(string(staged), "UUID=data-uuid /data ext4 defaults,nofail 0 0\n") {
		t.Fatalf("staging: %s %v", staged, err)
	}
	existing := diskMountRecord{Source: device.Name, Target: req.Target, Type: "ext4", Options: "nofail,defaults"}
	if got, err := stageDiskFstab(staged, []diskMountRecord{existing}, device, req, "defaults,nofail"); err != nil || string(got) != string(staged) {
		t.Fatalf("idempotence: %s %v", got, err)
	}
	for _, conflict := range []diskMountRecord{
		{Source: device.Name, Target: "/other", Type: "ext4", Options: "defaults,nofail"},
		{Source: "/dev/other", Target: "/data", Type: "ext4", Options: "defaults,nofail"},
		{Source: device.Name, Target: "/data", Type: "xfs", Options: "defaults,nofail"},
		{Source: device.Name, Target: "/data", Type: "ext4", Options: "defaults"},
	} {
		if _, err := stageDiskFstab(raw, []diskMountRecord{conflict}, device, req, "defaults,nofail"); err == nil {
			t.Fatalf("accepted conflict: %+v", conflict)
		}
	}
	if _, err := stageDiskFstab(raw, []diskMountRecord{existing, existing}, device, req, "defaults,nofail"); err == nil {
		t.Fatal("accepted duplicate entries")
	}
	manager := testDiskManager(t, nil)
	if err := os.WriteFile(manager.fstabPath, []byte("UUID=x /data\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readDiskFstab(manager.fstabPath); err == nil {
		t.Fatal("accepted malformed fstab")
	}
}

func encodeTestRdev(major, minor uint64) uint64 {
	return ((major & 0xfff) << 8) | (minor & 0xff) | ((minor & 0xffffff00) << 12) | ((major & 0xfffff000) << 32)
}

func TestDiskDeviceNumberCodec(t *testing.T) {
	for _, pair := range [][2]uint64{{8, 16}, {253, 1}, {259, 65536}, {0x12345, 0x54321}} {
		rdev := encodeTestRdev(pair[0], pair[1])
		if linuxDevMajor(rdev) != pair[0] || linuxDevMinor(rdev) != pair[1] {
			t.Fatalf("rdev roundtrip failed for %v: %#x -> %d:%d", pair, rdev, linuxDevMajor(rdev), linuxDevMinor(rdev))
		}
	}
}

func TestDiskMountTransactionOffline(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux path semantics; all commands are mocked")
	}
	wantOK := map[string]bool{"success": true, "other-device-open": true, "fd-closed-race": true, "self-fd": true, "target-empty-json": true}
	for _, scenario := range []string{
		"success", "mount-failure", "concurrent-fstab", "busy", "other-device-open", "fd-closed-race", "self-fd",
		"probe-failure", "fd-probe-failure", "target-probe-output", "target-probe-missing", "target-probe-mounted", "target-empty-json", "wrong-device",
	} {
		t.Run(scenario, func(t *testing.T) {
			block := testDiskBlock("/dev/vdb")
			manager := testDiskManager(t, []diskBlock{block})
			originalRun := manager.run
			originalReadDir := manager.readDir
			target := filepath.Join(t.TempDir(), "data")
			mounted, unmounted, mountCalls := false, false, 0
			rdev := encodeTestRdev(8, 16)

			baseReadDir := func(path string) ([]os.DirEntry, error) {
				if scenario == "probe-failure" && path == manager.procRoot {
					return nil, fmt.Errorf("proc unavailable")
				}
				if scenario == "busy" || scenario == "other-device-open" || scenario == "fd-closed-race" || scenario == "fd-probe-failure" {
					if path == manager.procRoot {
						return []os.DirEntry{fakeDirEntry{name: "4321", dir: true}}, nil
					}
					if path == filepath.Join(manager.procRoot, "4321", "fd") {
						return []os.DirEntry{fakeDirEntry{name: "3"}}, nil
					}
				}
				if scenario == "self-fd" && path == manager.procRoot {
					return []os.DirEntry{fakeDirEntry{name: strconv.Itoa(os.Getpid()), dir: true}}, nil
				}
				if scenario == "self-fd" && path == filepath.Join(manager.procRoot, strconv.Itoa(os.Getpid()), "fd") {
					return []os.DirEntry{fakeDirEntry{name: "3"}}, nil
				}
				return originalReadDir(path)
			}
			manager.readDir = baseReadDir
			manager.blockRdev = func(string) (uint64, error) {
				if scenario == "fd-closed-race" {
					return 0, os.ErrNotExist
				}
				if scenario == "fd-probe-failure" {
					return 0, fmt.Errorf("stat denied")
				}
				if scenario == "other-device-open" {
					return encodeTestRdev(8, 99), nil
				}
				return rdev, nil
			}
			manager.run = func(name string, args ...string) (string, int, error) {
				switch name {
				case "lsblk":
					return originalRun(name, args...)
				case "blkid":
					if args[2] == "UUID" {
						return block.UUID, 0, nil
					}
					return block.Filesystem, 0, nil
				case "fuser":
					t.Fatalf("fuser must not be used: %v", args)
				case "mount":
					mountCalls++
					if scenario == "mount-failure" {
						return "", 1, fmt.Errorf("mount failed")
					}
					mounted = true
					if scenario == "concurrent-fstab" {
						if err := os.WriteFile(manager.fstabPath, []byte("# concurrent change\n"), 0600); err != nil {
							t.Fatal(err)
						}
					}
					return "", 0, nil
				case "umount":
					unmounted, mounted = true, false
					return "", 0, nil
				case "findmnt":
					if args[0] == "--verify" {
						return "", 0, nil
					}
					if len(args) > 1 && args[1] == "--mountpoint" && !mounted {
						switch scenario {
						case "target-probe-output":
							return "findmnt: cannot verify mountpoint", 1, fmt.Errorf("exit status 1")
						case "target-probe-missing":
							return "", 0, fmt.Errorf("missing executable")
						case "target-probe-mounted":
							raw, _ := json.Marshal(map[string]any{"filesystems": []diskMountRecord{{Source: "/dev/other", Target: target, Type: "ext4", Number: "8:99"}}})
							return string(raw), 0, nil
						case "target-empty-json":
							return `{"filesystems":[]}`, 1, fmt.Errorf("exit status 1")
						}
						return "", 1, fmt.Errorf("not mounted")
					}
					if !mounted {
						return "", 1, fmt.Errorf("not mounted")
					}
					number := block.MajorMinor
					if scenario == "wrong-device" {
						number = "8:99"
					}
					raw, _ := json.Marshal(map[string]any{"filesystems": []diskMountRecord{{Source: block.Name, Target: target, Type: block.Filesystem, Number: number}}})
					return string(raw), 0, nil
				}
				t.Fatalf("unexpected command: %s %v", name, args)
				return "", 0, nil
			}
			backup, err := manager.mount(diskMountRequest{Device: block.Name, UUID: block.UUID, MajorMinor: block.MajorMinor, Target: target, Persistent: true})
			if (err == nil) != wantOK[scenario] {
				t.Fatalf("result: %v", err)
			}
			if scenario == "busy" && err != nil && !strings.Contains(err.Error(), "4321") {
				t.Fatalf("busy error should name PID: %v", err)
			}
			raw, readErr := os.ReadFile(manager.fstabPath)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if wantOK[scenario] {
				if !mounted || !strings.Contains(string(raw), "UUID="+block.UUID+" "+target) || backup == "" {
					t.Fatalf("incomplete mount: %s", raw)
				}
				if info, err := os.Stat(backup); err != nil || info.Mode().Perm() != 0600 {
					t.Fatalf("unsafe backup: %v", err)
				}
			} else if strings.Contains(string(raw), "UUID="+block.UUID) {
				t.Fatal("failure modified fstab")
			}
			if scenario == "concurrent-fstab" && (!unmounted || string(raw) != "# concurrent change\n") {
				t.Fatal("did not preserve concurrent change and undo own mount")
			}
			if scenario == "wrong-device" && unmounted {
				t.Fatal("unmounted another device")
			}
			switch scenario {
			case "busy", "probe-failure", "fd-probe-failure", "target-probe-output", "target-probe-missing", "target-probe-mounted":
				if mountCalls != 0 {
					t.Fatal("mounted an occupied or uncertain device/target")
				}
			}
		})
	}
}

type fakeDirEntry struct {
	name string
	dir  bool
}

func (f fakeDirEntry) Name() string               { return f.name }
func (f fakeDirEntry) IsDir() bool                { return f.dir }
func (f fakeDirEntry) Type() os.FileMode          { return 0 }
func (f fakeDirEntry) Info() (os.FileInfo, error) { return nil, nil }

func TestDiskModuleRoutesAndLegacyInstall(t *testing.T) {
	gin.SetMode(gin.TestMode)
	module := &Module{}
	router := gin.New()
	module.Register(router.Group("/api"), router.Group("/rw"), router.Group("/admin"))
	foundRead, foundWrite := false, false
	for _, route := range router.Routes() {
		if route.Path == "/api/apps/disks" && route.Method == http.MethodGet {
			foundRead = true
		}
		if route.Path == "/admin/apps/disks/mount" && route.Method == http.MethodPost {
			foundWrite = true
		}
		if route.Path == "/api/apps/disks/mount" {
			t.Fatal("mount mutation registered outside admin group")
		}
	}
	if !foundRead || !foundWrite {
		t.Fatal("missing disk module routes")
	}
	for _, key := range []string{"disk-mount", "disk-mount@" + strings.Repeat("a", 64)} {
		request := httptest.NewRequest(http.MethodPost, "/api/apps", strings.NewReader(`{"app_key":"`+key+`","name":"disk-test"}`))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if !strings.Contains(response.Body.String(), "请打开硬盘挂载模块") {
			t.Fatalf("legacy install not blocked: %s", response.Body.String())
		}
	}
	if diskModuleTemplate()["kind"] != "module" || diskModuleTemplate()["source"] != "builtin" {
		t.Fatal("disk manager is not a builtin module")
	}
}
