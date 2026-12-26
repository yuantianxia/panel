package appstore

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"cnb.cool/hanyuxin/panel/internal/aptrepo"
)

const (
	mysqlKeyFPR        = "BCA43417C3B485DD128EC6D4B7B3B788A8D3785C"
	redisOldKeyFPR     = "54318FA4052D1E61A6B6F7BB5F4349D6BF53AA0C"
	redisOldShortKeyID = "5F4349D6BF53AA0C"
	redisNewKeyFPR     = "7D18B3118601AE8E7164060C1DAFBC586C45B649"
	mysqlKeyURL        = "https://repo.mysql.com/RPM-GPG-KEY-mysql-2025"
	mysqlListPath      = "/etc/apt/sources.list.d/mysql-org.list"
	mariadbListPath    = "/etc/apt/sources.list.d/mariadb-org.list"
	redisListPath      = "/etc/apt/sources.list.d/redis.list"
	pgdgListPath       = "/etc/apt/sources.list.d/pgdg.list"
	nginxListPath      = "/etc/apt/sources.list.d/nginx-org.list"
)

// pkgBaseOptions 为隔离 apt 选择系统基础镜像站：非 official/off 时优先用户镜像源，
// 未收录 apt 的镜像 ID（如 Docker 镜像 ID）回退默认阿里云公网镜像，避免意外走慢速海外源。
func pkgBaseOptions(srcID string) aptrepo.Options {
	msrc, ok := aptMirrorSource(srcID)
	if !ok {
		if srcID != "official" && srcID != "off" {
			msrc, _ = aptMirrorSource("auto")
			ok = msrc.AptDebian != "" || msrc.AptUbuntu != ""
		}
	}
	if !ok {
		return aptrepo.Options{}
	}
	return aptrepo.Options{DebianMirror: msrc.AptDebian, UbuntuMirror: msrc.AptUbuntu}
}

// pkgThirdPartyLists 返回官方仓库安装完成后需要并入最终隔离 apt 的第三方源文件。
func pkgThirdPartyLists(tplKey string) []string {
	switch tplKey {
	case "mysql":
		return []string{mysqlListPath}
	case "mariadb":
		return []string{mariadbListPath}
	case "redis-pkg":
		return []string{redisListPath}
	case "postgresql-pkg":
		return []string{pgdgListPath}
	case "nginx-pkg":
		return []string{nginxListPath}
	}
	return nil
}

// shSingleQuote 用 POSIX 单引号安全包裹字面量。
func shSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// repoLinesVerifyShell 按候选顺序写入 listFile 并用隔离 apt 预检源签名与可达性；
// 一旦某个候选成功即保留该配置，全部失败则删除坏源文件并报错。
func repoLinesVerifyShell(listFile string, lines []string, label string) string {
	quoted := make([]string, 0, len(lines))
	for _, line := range lines {
		quoted = append(quoted, shSingleQuote(line))
	}
	opts := aptrepo.Options{ExtraLists: []string{listFile}, SkipBaseOS: true, LockTimeout: 600}
	var b strings.Builder
	b.WriteString("ok=0; for CLU_RL in " + strings.Join(quoted, " ") + "; do ")
	b.WriteString(`echo "$CLU_RL" > ` + listFile + ` && ( ` + opts.UpdateShell() + ` ) && ok=1; `)
	b.WriteString(`[ $ok -eq 1 ] && break; done; `)
	b.WriteString(`if [ $ok -ne 1 ]; then rm -f ` + listFile + `; echo ` + shSingleQuote(label+"所有候选仓库均更新失败（签名或网络不可达），已清理失败源配置") + ` >&2; exit 1; fi`)
	return b.String()
}

// mysqlRepoBases 按源选择 MySQL APT 仓库候选基址（TUNA 镜像同步较新，官方源兜底）。
func mysqlRepoBases(srcID, osID string) []string {
	if osID != "ubuntu" {
		osID = "debian"
	}
	official := "https://repo.mysql.com/apt/" + osID
	tuna := "https://mirrors.tuna.tsinghua.edu.cn/mysql/apt/" + osID
	if srcID == "official" || srcID == "off" {
		return []string{official, tuna}
	}
	return []string{tuna, official}
}

// mysqlRepoPre 生成 MySQL 官方仓库配置脚本：装基础工具（隔离源）→ 下载并校验 2025 续期密钥
// （覆盖旧 2023 过期密钥）→ 清理旧 dbmgr trusted=yes 残留 mysql.list → 候选源预检验签后落盘。
func mysqlRepoPre(comps []string, srcID string) ([]string, error) {
	osID, cn := osRelease()
	if cn == "" {
		return nil, fmt.Errorf("无法识别发行版代号（VERSION_CODENAME 为空）")
	}
	if runtime.GOARCH != "amd64" {
		return nil, fmt.Errorf("MySQL 官方 apt 仓库仅提供 amd64 包，当前架构请使用 MariaDB 或容器版本")
	}
	if osID != "debian" && osID != "ubuntu" {
		osID = "debian"
	}
	baseOpt := pkgBaseOptions(srcID)
	baseOpt.LockTimeout = 900
	toolShell := baseOpt.InstallShell([]string{"curl", "ca-certificates", "gnupg"}, false)
	keyShell := aptrepo.KeyDownloadShell("/usr/share/keyrings/mysql.gpg", mysqlKeyFPR, mysqlKeyURL)
	compStr := strings.Join(comps, " ")
	bases := mysqlRepoBases(srcID, osID)
	lines := make([]string, 0, len(bases))
	for _, b := range bases {
		lines = append(lines, fmt.Sprintf("deb [signed-by=/usr/share/keyrings/mysql.gpg] %s %s %s", b, cn, compStr))
	}
	// 旧版 dbmgr 写过 [trusted=yes] 的 mysql.list 或残留的失效 mysql 源，验收新源成功后一并清理。
	cleanup := `; if [ -f /etc/apt/sources.list.d/mysql.list ] && grep -qE 'repo\.mysql\.com|/mysql/apt/' /etc/apt/sources.list.d/mysql.list; then rm -f /etc/apt/sources.list.d/mysql.list; fi`
	verifyShell := repoLinesVerifyShell(mysqlListPath, lines, "MySQL 仓库") + cleanup
	return []string{toolShell, keyShell, verifyShell}, nil
}

// mysqlDefaultRepoVersion 默认优先选择最新 8.4 LTS（长期支持线），无则取列表首个 8/9 版本。
func mysqlDefaultRepoVersion(vers []AppVersion) string {
	for _, v := range vers {
		if strings.HasPrefix(v.Version, "8.4.") {
			return v.Version
		}
	}
	for _, v := range vers {
		if strings.HasPrefix(v.Version, "8.") || strings.HasPrefix(v.Version, "9.") {
			return v.Version
		}
	}
	if len(vers) > 0 {
		return vers[0].Version
	}
	return ""
}

// mysqlSortKey 取 MySQL apt 版本号中的数值点分段部分（如 8.4.13.1-1debian12 → 8.4.13.1），避免 verLess 解析非数字后缀归零。
func mysqlSortKey(v string) string {
	if i := strings.IndexByte(v, '-'); i >= 0 {
		v = v[:i]
	}
	if i := strings.IndexByte(v, ':'); i >= 0 {
		v = v[i+1:]
	}
	return v
}

// pgdgVersions 拉取 PGDG 仓库（阿里云/腾讯云镜像优先，官方兜底）当前发行版可用的大版本列表。
var pgdgVerCache struct {
	mu   sync.Mutex
	vers []AppVersion
	at   time.Time
}

func pgdgVersions(codename string) []AppVersion {
	if codename == "" {
		return nil
	}
	pgdgVerCache.mu.Lock()
	defer pgdgVerCache.mu.Unlock()
	if pgdgVerCache.vers != nil && time.Since(pgdgVerCache.at) < 6*time.Hour {
		return pgdgVerCache.vers
	}
	arch := runtime.GOARCH
	suffix := fmt.Sprintf("/dists/%s-pgdg/main/binary-%s/Packages.gz", codename, arch)
	bases := []string{
		"https://mirrors.aliyun.com/postgresql/repos/apt",
		"https://mirrors.cloud.tencent.com/postgresql/repos/apt",
		"https://apt.postgresql.org/pub/repos/apt",
	}
	for _, base := range bases {
		data, err := httpGet(base+suffix, 20*time.Second, 8<<20)
		if err != nil {
			continue
		}
		if vers := parsePGDGMajorVersions(data); len(vers) > 0 {
			pgdgVerCache.vers = vers
			pgdgVerCache.at = time.Now()
			return vers
		}
	}
	return nil
}

func parsePGDGMajorVersions(gzData []byte) []AppVersion {
	zr, err := gzip.NewReader(bytes.NewReader(gzData))
	if err != nil {
		return nil
	}
	defer zr.Close()
	seen := map[int]bool{}
	var nums []int
	sc := bufio.NewScanner(zr)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		maj, ok := strings.CutPrefix(line, "Package: postgresql-")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(maj)
		if err != nil || n < 13 || n > 99 || seen[n] {
			continue
		}
		seen[n] = true
		nums = append(nums, n)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(nums)))
	out := make([]AppVersion, 0, len(nums))
	for i, n := range nums {
		note := "PGDG 官方仓库"
		if i == 0 {
			note = "PGDG 最新主线"
		}
		out = append(out, AppVersion{Version: strconv.Itoa(n), Note: note})
	}
	return out
}

// pgdgRepoCandidates 按下载源偏好返回 PGDG 仓库候选基址（均实测 trixie/bookworm 签名可用）。
func pgdgRepoCandidates(srcID string) []string {
	const (
		official = "https://apt.postgresql.org/pub/repos/apt"
		aliyun   = "https://mirrors.aliyun.com/postgresql/repos/apt"
		tencent  = "https://mirrors.cloud.tencent.com/postgresql/repos/apt"
	)
	switch srcID {
	case "official", "off":
		return []string{official, aliyun, tencent}
	case "tencent", "tencent-in":
		return []string{tencent, aliyun, official}
	default:
		return []string{aliyun, tencent, official}
	}
}

// pgdgKeyPre PGDG 签名密钥下载：官方/镜像多候选回退（服务器 DNS 抖动时镜像仍可下载）。
const pgdgKeyringPath = "/etc/apt/keyrings/postgresql-pgdg.gpg"

func pgdgKeyPre() string {
	return aptrepo.KeyDownloadShell(pgdgKeyringPath, "B97B0AFCAA1A47F044F244A07FCC7D46ACCC4CF8",
		"https://mirrors.aliyun.com/postgresql/repos/apt/ACCC4CF8.asc",
		"https://mirrors.cloud.tencent.com/postgresql/repos/apt/ACCC4CF8.asc",
		"https://www.postgresql.org/media/keys/ACCC4CF8.asc",
	)
}

// mariadbRepoCandidates 按源选择 MariaDB APT 仓库候选基址。
func mariadbRepoCandidates(ver, srcID string) []string {
	const (
		aliyun   = "https://mirrors.aliyun.com/mariadb/repo/"
		tencent  = "https://mirrors.cloud.tencent.com/mariadb/repo/"
		internal = "http://mirrors.tencentyun.com/mariadb/repo/"
		official = "https://deb.mariadb.org/"
	)
	switch srcID {
	case "official", "off":
		return []string{official + ver, aliyun + ver}
	case "tencent":
		return []string{tencent + ver, aliyun + ver, official + ver}
	case "tencent-in":
		return []string{internal + ver, tencent + ver, aliyun + ver}
	default:
		return []string{aliyun + ver, tencent + ver, official + ver}
	}
}

// filterMariaDBVersionsForDistro 并发探测各版本目录是否存在当前发行版的 Release 文件，
// 剔除在 Debian 13 上仅有目录但 404 的旧分支（如 10.11/11.4），避免写入不可用源。
func filterMariaDBVersionsForDistro(cands []string, base, osID, cn string) []string {
	if base == "" || osID == "" || cn == "" || len(cands) == 0 {
		return nil
	}
	ok := make([]bool, len(cands))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, v := range cands {
		wg.Add(1)
		go func(i int, v string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			u := base + "/" + v + "/" + osID + "/dists/" + cn + "/Release"
			if _, err := httpGet(u, 10*time.Second, 1<<20); err == nil {
				ok[i] = true
			}
		}(i, v)
	}
	wg.Wait()
	out := make([]string, 0, len(cands))
	for i, v := range cands {
		if ok[i] {
			out = append(out, v)
		}
	}
	return out
}

// mariadbVersionListNote 为 MariaDB 版本生成说明文案。
func mariadbVersionListNote(v string) string {
	if strings.Contains(v, "rolling") {
		return "官方仓库 · 滚动分支（镜像站）"
	}
	if strings.Count(v, ".") >= 2 {
		return "官方仓库 · 指定小版本（镜像站）"
	}
	return "官方仓库 · 稳定分支（镜像站）"
}

// nginxRepoCandidates Nginx 官方 apt 源候选（USTC 镜像已实测同密钥验签通过且国内更快）。
func nginxRepoCandidates(srcID string) []string {
	const (
		official = "https://nginx.org/packages"
		ustc     = "https://mirrors.ustc.edu.cn/nginx"
	)
	if srcID == "official" || srcID == "off" {
		return []string{official, ustc}
	}
	return []string{ustc, official}
}
