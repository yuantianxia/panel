package appstore

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/execx"
)

var diskMountMu sync.Mutex
var diskDevicePattern = regexp.MustCompile(`^/dev/[a-zA-Z0-9/_-]+$`)
var diskNumberPattern = regexp.MustCompile(`^\d+:\d+$`)
var diskTargetPattern = regexp.MustCompile(`^/[a-zA-Z0-9/_.-]+$`)
var diskUUIDPattern = regexp.MustCompile(`^[a-zA-Z0-9-]{1,128}$`)

type diskDevice struct {
	Name        string   `json:"name"`
	Parent      string   `json:"parent"`
	Type        string   `json:"type"`
	Size        uint64   `json:"size"`
	Model       string   `json:"model"`
	Filesystem  string   `json:"filesystem"`
	UUID        string   `json:"uuid"`
	MajorMinor  string   `json:"major_minor"`
	Mountpoints []string `json:"mountpoints"`
	ReadOnly    bool     `json:"readonly"`
	System      bool     `json:"system"`
	Persistent  bool     `json:"persistent"`
	Reason      string   `json:"reason"`
}

type diskBlock struct {
	Name        string      `json:"name"`
	Type        string      `json:"type"`
	Size        json.Number `json:"size"`
	Model       string      `json:"model"`
	Filesystem  string      `json:"fstype"`
	UUID        string      `json:"uuid"`
	MajorMinor  string      `json:"maj:min"`
	Mountpoints []*string   `json:"mountpoints"`
	ReadOnly    bool        `json:"ro"`
	Children    []diskBlock `json:"children"`
}

type diskMountRequest struct {
	Device     string `json:"device" binding:"required"`
	UUID       string `json:"uuid" binding:"required"`
	MajorMinor string `json:"major_minor" binding:"required"`
	Target     string `json:"mount_point" binding:"required"`
	Persistent bool   `json:"persistent"`
	ReadOnly   bool   `json:"readonly"`
}

type diskMountRecord struct {
	Source   string            `json:"source"`
	Target   string            `json:"target"`
	Type     string            `json:"fstype"`
	Options  string            `json:"options"`
	Number   string            `json:"maj:min"`
	Children []diskMountRecord `json:"children"`
}

type diskManager struct {
	run       func(string, ...string) (string, int, error)
	readDir   func(string) ([]os.DirEntry, error)
	blockRdev func(string) (uint64, error)
	fstabPath string
	sysRoot   string
	swapPath  string
	procRoot  string
}

func newDiskManager() *diskManager {
	return &diskManager{
		run: func(name string, args ...string) (string, int, error) {
			out, code, err := execx.Run("disk-mount", 30*time.Second, name, args...)
			if err != nil {
				return out, code, fmt.Errorf("%s 执行失败：%w；%s", name, err, strings.TrimSpace(out))
			}
			return out, code, nil
		},
		readDir: os.ReadDir, blockRdev: pathBlockRdev,
		fstabPath: "/etc/fstab", sysRoot: "/sys/dev/block", swapPath: "/proc/swaps", procRoot: "/proc",
	}
}

func diskModuleTemplate() gin.H {
	return gin.H{"key": "disk-mount", "name": "硬盘挂载", "desc": "自动检测硬盘与分区，选择已有文件系统配置挂载；按 UUID 保存开机自动挂载，无需安装脚本。", "kind": "module", "source": "builtin", "category": "运维工具", "params": []Param{}}
}

func decodeFstabField(value string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(value)
}

func readDiskFstab(path string) ([]byte, []diskMountRecord, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("fstab 必须为可读的普通文件")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var records []diskMountRecord
	for _, line := range strings.Split(string(raw), "\n") {
		line, _, _ = strings.Cut(line, "#")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) < 4 || len(fields) > 6 {
			return nil, nil, fmt.Errorf("fstab 存在无法解析的条目，请先检查配置")
		}
		records = append(records, diskMountRecord{Source: decodeFstabField(fields[0]), Target: decodeFstabField(fields[1]), Type: fields[2], Options: fields[3]})
	}
	return raw, records, nil
}

func diskSystemTree(block diskBlock) bool {
	for _, point := range block.Mountpoints {
		if point != nil && (*point == "/" || *point == "/boot" || strings.HasPrefix(*point, "/boot/") || *point == "/usr" || *point == "/var" || *point == "/etc") {
			return true
		}
	}
	for _, child := range block.Children {
		if diskSystemTree(child) {
			return true
		}
	}
	return false
}

func (m *diskManager) collect() ([]diskDevice, error) {
	out, _, err := m.run("lsblk", "--bytes", "--json", "--paths", "--output", "NAME,TYPE,SIZE,MODEL,FSTYPE,UUID,MOUNTPOINTS,RO,MAJ:MIN")
	if err != nil {
		return nil, err
	}
	var result struct {
		Devices []diskBlock `json:"blockdevices"`
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil || result.Devices == nil {
		return nil, fmt.Errorf("硬盘检测结果无效，请检查 lsblk 是否支持 JSON 和 MOUNTPOINTS")
	}
	_, fstab, err := readDiskFstab(m.fstabPath)
	if err != nil {
		return nil, err
	}
	swaps, err := os.ReadFile(m.swapPath)
	if err != nil {
		return nil, fmt.Errorf("无法核验交换分区：%w", err)
	}
	swapDevices := map[string]bool{}
	for _, line := range strings.Split(string(swaps), "\n")[1:] {
		if fields := strings.Fields(line); len(fields) > 0 {
			swapDevices[decodeFstabField(fields[0])] = true
		}
	}
	devices := []diskDevice{}
	var walk func(diskBlock, string, bool)
	walk = func(block diskBlock, parent string, system bool) {
		if block.Type == "loop" || block.Type == "rom" {
			return
		}
		size, sizeErr := strconv.ParseUint(string(block.Size), 10, 64)
		device := diskDevice{Name: block.Name, Parent: parent, Type: block.Type, Size: size, Model: strings.TrimSpace(block.Model), Filesystem: block.Filesystem, UUID: block.UUID, MajorMinor: block.MajorMinor, ReadOnly: block.ReadOnly, System: system, Mountpoints: []string{}}
		for _, point := range block.Mountpoints {
			if point != nil && *point != "" {
				device.Mountpoints = append(device.Mountpoints, *point)
			}
		}
		for _, entry := range fstab {
			if (device.UUID != "" && entry.Source == "UUID="+device.UUID) || entry.Source == device.Name {
				device.Persistent = true
			}
		}
		switch {
		case !diskDevicePattern.MatchString(device.Name) || !diskNumberPattern.MatchString(device.MajorMinor) || sizeErr != nil || size == 0:
			device.Reason = "设备信息不完整，无法安全挂载"
		case system:
			device.Reason = "系统盘，禁止操作"
		case block.ReadOnly:
			device.Reason = "只读设备，禁止操作"
		case block.Type != "disk" && block.Type != "part":
			device.Reason = "不支持直接操作此设备类型"
		case len(block.Children) > 0:
			device.Reason = "包含分区，请选择可用分区"
		case swapDevices[block.Name] || block.Filesystem == "swap":
			device.Reason = "交换分区，禁止操作"
		case len(device.Mountpoints) > 0:
			device.Reason = "已挂载，无需重复挂载"
		default:
			holders, err := m.readDir(filepath.Join(m.sysRoot, block.MajorMinor, "holders"))
			switch {
			case err != nil:
				device.Reason = "无法核验设备占用状态"
			case len(holders) > 0:
				device.Reason = "设备被 LVM、RAID 或其他设备占用"
			case block.Filesystem == "":
				device.Reason = "没有文件系统，请先分区或格式化；本模块不会格式化硬盘"
			case block.Filesystem != "ext4" && block.Filesystem != "xfs":
				device.Reason = "仅支持已有 ext4 / xfs 文件系统"
			case !diskUUIDPattern.MatchString(block.UUID):
				device.Reason = "无法读取有效的文件系统 UUID"
			}
		}
		devices = append(devices, device)
		for _, child := range block.Children {
			walk(child, block.Name, system)
		}
	}
	for _, block := range result.Devices {
		walk(block, "", diskSystemTree(block))
	}
	counts := map[string]int{}
	for _, device := range devices {
		if device.UUID != "" {
			counts[device.UUID]++
		}
	}
	for index := range devices {
		if devices[index].Reason == "" && counts[devices[index].UUID] != 1 {
			devices[index].Reason = "UUID 重复，无法确定唯一设备"
		}
	}
	return devices, nil
}

func validateDiskTarget(target string) error {
	if !diskTargetPattern.MatchString(target) || len(target) > 4096 || target == "/" || strings.Contains(target, "//") || filepath.ToSlash(filepath.Clean(target)) != target {
		return fmt.Errorf("挂载点必须是规范的绝对目录，不支持空白、根目录或路径别名")
	}
	for _, protected := range []string{"/etc", "/boot", "/usr", "/bin", "/sbin", "/lib", "/lib64", "/dev", "/proc", "/sys", "/run", "/var"} {
		if target == protected || strings.HasPrefix(target, protected+"/") {
			return fmt.Errorf("不能覆盖系统目录，请使用 /data 或 /mnt 下的独立空目录")
		}
	}
	return nil
}

func parseDiskMounts(out string) ([]diskMountRecord, error) {
	var result struct {
		Records []diskMountRecord `json:"filesystems"`
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil || result.Records == nil {
		return nil, fmt.Errorf("无法解析挂载配置，未修改系统")
	}
	var records []diskMountRecord
	var walk func([]diskMountRecord)
	walk = func(items []diskMountRecord) {
		for _, item := range items {
			records = append(records, item)
			walk(item.Children)
		}
	}
	walk(result.Records)
	return records, nil
}

func sameDiskOptions(a, b string) bool {
	options := func(value string) map[string]bool {
		result := map[string]bool{}
		for _, option := range strings.Split(value, ",") {
			result[option] = true
		}
		return result
	}
	left, right := options(a), options(b)
	if len(left) != len(right) {
		return false
	}
	for option := range left {
		if !right[option] {
			return false
		}
	}
	return true
}

func stageDiskFstab(raw []byte, records []diskMountRecord, device diskDevice, req diskMountRequest, options string) ([]byte, error) {
	matches := 0
	for _, entry := range records {
		same := entry.Source == device.Name || entry.Source == "UUID="+device.UUID
		if same || entry.Target == req.Target {
			if !req.Persistent || !same || entry.Target != req.Target || entry.Type != device.Filesystem || !sameDiskOptions(entry.Options, options) {
				return nil, fmt.Errorf("fstab 已有冲突条目，请先核对该设备的挂载目录及参数")
			}
			matches++
		}
	}
	if matches > 1 {
		return nil, fmt.Errorf("fstab 存在重复条目，未修改配置")
	}
	if matches == 1 || !req.Persistent {
		return raw, nil
	}
	return []byte(strings.TrimRight(string(raw), "\n") + "\nUUID=" + device.UUID + " " + req.Target + " " + device.Filesystem + " " + options + " 0 0\n"), nil
}

func (m *diskManager) mountedAs(device diskDevice, target string) bool {
	out, _, err := m.run("findmnt", "--json", "--mountpoint", target, "--output", "SOURCE,TARGET,FSTYPE,MAJ:MIN")
	if err != nil {
		return false
	}
	records, err := parseDiskMounts(out)
	return err == nil && len(records) == 1 && records[0].Number == device.MajorMinor && records[0].Target == target && records[0].Type == device.Filesystem
}

func linuxDevMajor(rdev uint64) uint64 {
	return ((rdev & 0x00000000000fff00) >> 8) | ((rdev & 0xfffff00000000000) >> 32)
}

func linuxDevMinor(rdev uint64) uint64 {
	return (rdev & 0xff) | ((rdev & 0x00000ffffff00000) >> 12)
}

func (m *diskManager) deviceUsers(device diskDevice) ([]string, error) {
	majorText, minorText, ok := strings.Cut(device.MajorMinor, ":")
	major, majorErr := strconv.ParseUint(majorText, 10, 64)
	minor, minorErr := strconv.ParseUint(minorText, 10, 64)
	if !ok || majorErr != nil || minorErr != nil {
		return nil, fmt.Errorf("设备号无效：%s", device.MajorMinor)
	}
	procs, err := m.readDir(m.procRoot)
	if err != nil {
		return nil, fmt.Errorf("读取进程目录失败：%w", err)
	}
	self := strconv.Itoa(os.Getpid())
	users := []string{}
	for _, entry := range procs {
		pid := entry.Name()
		if !entry.IsDir() || pid == self {
			continue
		}
		if _, err := strconv.Atoi(pid); err != nil {
			continue
		}
		fdDir := filepath.Join(m.procRoot, pid, "fd")
		fds, err := m.readDir(fdDir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("核验进程 %s 句柄失败：%w", pid, err)
		}
		for _, fd := range fds {
			rdev, err := m.blockRdev(filepath.Join(fdDir, fd.Name()))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("核验进程 %s 句柄失败：%w", pid, err)
			}
			if rdev != 0 && linuxDevMajor(rdev) == major && linuxDevMinor(rdev) == minor {
				users = append(users, pid)
				break
			}
		}
	}
	return users, nil
}

func writeDiskConfig(path string, raw []byte, mode os.FileMode) (string, error) {
	file, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".clupanel-*")
	if err != nil {
		return "", err
	}
	name := file.Name()
	if err = file.Chmod(mode); err == nil {
		_, err = file.Write(raw)
	}
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

func (m *diskManager) mount(req diskMountRequest) (backup string, err error) {
	if err := validateDiskTarget(req.Target); err != nil {
		return "", err
	}
	devices, err := m.collect()
	if err != nil {
		return "", err
	}
	var device diskDevice
	for _, candidate := range devices {
		if candidate.Name == req.Device && candidate.UUID == req.UUID && candidate.MajorMinor == req.MajorMinor {
			device = candidate
			break
		}
	}
	if device.Name == "" {
		return "", fmt.Errorf("设备已变化，请重新检测后选择硬盘")
	}
	if device.Reason != "" {
		return "", fmt.Errorf("%s", device.Reason)
	}
	for _, field := range []struct{ key, expected string }{{"UUID", device.UUID}, {"TYPE", device.Filesystem}} {
		out, _, err := m.run("blkid", "-p", "-s", field.key, "-o", "value", "--", device.Name)
		if err != nil || strings.TrimSpace(out) != field.expected {
			return "", fmt.Errorf("文件系统身份校验失败，请重新检测设备")
		}
	}
	for parent := req.Target; ; parent = filepath.Dir(parent) {
		if _, err := os.Lstat(parent); os.IsNotExist(err) {
			continue
		}
		resolved, err := filepath.EvalSymlinks(parent)
		if err != nil || resolved != parent {
			return "", fmt.Errorf("挂载点不得包含软链接或路径别名")
		}
		break
	}
	if err := os.MkdirAll(req.Target, 0755); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(req.Target)
	if err != nil || len(entries) != 0 {
		return "", fmt.Errorf("挂载点必须为空目录，不能覆盖已有文件")
	}
	raw, existing, err := readDiskFstab(m.fstabPath)
	if err != nil {
		return "", err
	}
	if len(existing) > 0 {
		out, _, err := m.run("findmnt", "--fstab", "--evaluate", "--json", "--tab-file", m.fstabPath, "--output", "SOURCE,TARGET,FSTYPE,OPTIONS")
		if err != nil {
			return "", err
		}
		existing, err = parseDiskMounts(out)
		if err != nil {
			return "", err
		}
		for index := range existing {
			if resolved, err := filepath.EvalSymlinks(existing[index].Source); err == nil {
				existing[index].Source = resolved
			}
		}
	}
	options := "defaults,nofail"
	if req.ReadOnly {
		options += ",ro"
	}
	staged, err := stageDiskFstab(raw, existing, device, req, options)
	if err != nil {
		return "", err
	}
	var temp string
	if req.Persistent {
		info, err := os.Stat(m.fstabPath)
		if err != nil {
			return "", err
		}
		temp, err = writeDiskConfig(m.fstabPath, staged, info.Mode().Perm())
		if err != nil {
			return "", err
		}
		defer os.Remove(temp)
		preserveFileOwner(temp, info)
		if _, _, err := m.run("findmnt", "--verify", "--tab-file", temp); err != nil {
			return "", fmt.Errorf("fstab 校验失败：%w", err)
		}
		backup, err = writeDiskConfig(m.fstabPath, raw, 0600)
		if err != nil {
			return "", fmt.Errorf("无法备份 fstab：%w", err)
		}
	}
	users, probeErr := m.deviceUsers(device)
	if probeErr != nil {
		return backup, fmt.Errorf("无法核验进程占用状态：%v，未挂载", probeErr)
	}
	if len(users) > 0 {
		shown := users
		if len(shown) > 5 {
			shown = shown[:5]
		}
		return backup, fmt.Errorf("设备正被进程占用（PID：%s），未挂载", strings.Join(shown, ", "))
	}
	latest, err := m.collect()
	if err != nil {
		return backup, err
	}
	ready := false
	for _, current := range latest {
		if current.Name == device.Name && current.UUID == device.UUID && current.MajorMinor == device.MajorMinor && current.Reason == "" {
			ready = true
		}
	}
	if !ready {
		return backup, fmt.Errorf("设备状态已变化，未挂载；请重新检测")
	}
	if resolved, err := filepath.EvalSymlinks(req.Target); err != nil || resolved != req.Target {
		return backup, fmt.Errorf("挂载目录已变化，未挂载")
	}
	if entries, err := os.ReadDir(req.Target); err != nil || len(entries) != 0 {
		return backup, fmt.Errorf("挂载目录已变化或不再为空，未挂载")
	}
	out, code, probeErr := m.run("findmnt", "--json", "--mountpoint", req.Target, "--output", "SOURCE,TARGET,FSTYPE")
	if code != 1 {
		if probeErr != nil {
			return backup, fmt.Errorf("挂载目录已被使用或无法核验：%v", probeErr)
		}
		return backup, fmt.Errorf("挂载目录已被使用或无法核验，未挂载")
	}
	if strings.TrimSpace(out) != "" {
		if records, parseErr := parseDiskMounts(out); parseErr != nil || len(records) != 0 {
			return backup, fmt.Errorf("挂载目录已被使用或无法核验，未挂载")
		}
	}
	if _, _, err = m.run("mount", "--source", device.Name, "--target", req.Target, "--types", device.Filesystem, "--options", options); err != nil {
		if m.mountedAs(device, req.Target) {
			_, _, undoErr := m.run("umount", "--", req.Target)
			if undoErr != nil {
				err = fmt.Errorf("%w；挂载回滚失败，请人工检查：%v", err, undoErr)
			}
		}
		return backup, err
	}
	defer func() {
		if err != nil && m.mountedAs(device, req.Target) {
			if _, _, undoErr := m.run("umount", "--", req.Target); undoErr != nil {
				err = fmt.Errorf("%w；挂载回滚失败，请人工检查：%v", err, undoErr)
			}
		}
	}()
	if !m.mountedAs(device, req.Target) {
		return backup, fmt.Errorf("实际挂载的设备、目录或文件系统不匹配；请人工核验，未写入 fstab")
	}
	if req.Persistent {
		current, _, readErr := readDiskFstab(m.fstabPath)
		if readErr != nil || string(current) != string(raw) {
			return backup, fmt.Errorf("fstab 在操作期间发生变化，未覆盖原配置")
		}
		if err = os.Rename(temp, m.fstabPath); err != nil {
			return backup, fmt.Errorf("保存 fstab 失败：%w", err)
		}
	}
	return backup, nil
}

func (m *Module) listDisks(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if runtime.GOOS != "linux" {
		core.OK(c, gin.H{"supported": false, "can_manage": false, "message": "硬盘挂载仅支持 Linux 面板服务器", "devices": []diskDevice{}})
		return
	}
	devices, err := newDiskManager().collect()
	if err != nil {
		core.Err(c, 500, "硬盘检测失败："+err.Error())
		return
	}
	core.OK(c, gin.H{"supported": true, "can_manage": c.GetString("role") == "admin" && os.Geteuid() == 0, "devices": devices})
}

func (m *Module) mountDisk(c *gin.Context) {
	var req diskMountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		core.Err(c, 400, "挂载需要 Linux 服务器上的 root 权限")
		return
	}
	if data, err := filepath.Abs(m.dataDir); err == nil && m.dataDir != "" {
		if req.Target == data || strings.HasPrefix(req.Target, data+"/") || strings.HasPrefix(data, req.Target+"/") {
			core.Err(c, 400, "不能覆盖面板数据目录")
			return
		}
	}
	if !diskMountMu.TryLock() {
		core.Err(c, 409, "其他挂载任务正在执行，请稍后重试")
		return
	}
	defer diskMountMu.Unlock()
	backup, err := newDiskManager().mount(req)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	core.OK(c, gin.H{"mount_point": req.Target, "persistent": req.Persistent, "backup": backup})
}
