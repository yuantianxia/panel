// Package aptrepo 生成隔离 APT 索引的安装/更新 shell 脚本：
// 仅使用临时 sourcelist（系统基础源 + 指定第三方源），不读取全局 sourceparts 中的残留坏源，
// 并在结束后清理临时文件、按单元是否存在恢复 unattended-upgrades。
package aptrepo

import (
	"regexp"
	"strconv"
	"strings"

	"cnb.cool/hanyuxin/panel/internal/region"
)

const (
	// 默认基础源用 http：首次安装 ca-certificates 之前系统可能尚无根证书，apt 自身仍有 InRelease 签名校验。
	DefaultDebianMirror = "http://mirrors.aliyun.com/debian"
	DefaultUbuntuMirror = "http://mirrors.aliyun.com/ubuntu"

	unattendedStop  = `if systemctl cat unattended-upgrades.service >/dev/null 2>&1; then systemctl stop unattended-upgrades >/dev/null 2>&1 || true; fi; `
	unattendedStart = `if systemctl cat unattended-upgrades.service >/dev/null 2>&1; then systemctl start unattended-upgrades >/dev/null 2>&1 || true; fi; `
)

var (
	pkgTokenRe   = regexp.MustCompile(`^[A-Za-z0-9/][A-Za-z0-9./+:~_=-]{0,119}$`)
	pinFieldRe   = regexp.MustCompile(`^[A-Za-z0-9=., _-]{1,80}$`)
	repoLineRe   = regexp.MustCompile(`^deb(\s+\[[A-Za-z0-9=,./ _-]+\])?\s+https?://[A-Za-z0-9./:_-]+\s+[A-Za-z0-9._-]+\s+[A-Za-z0-9 ._-]*$`)
	listPathRe   = regexp.MustCompile(`^/[A-Za-z0-9/._*-]+\.list$`)
	mirrorHostRe = regexp.MustCompile(`^https?://[A-Za-z0-9.:/_-]+$`)
	keyPathRe    = regexp.MustCompile(`^/[A-Za-z0-9/._-]+$`)
	keyURLRe     = regexp.MustCompile(`^https?://[A-Za-z0-9./:?=_-]+$`)
)

// Options 描述一次隔离 apt 运行的源与 pin 配置。
type Options struct {
	DebianMirror string   // Debian 基础源基址（空则用官方 deb.debian.org）
	UbuntuMirror string   // Ubuntu 基础源基址（空则用官方 archive.ubuntu.com）
	ExtraLists   []string // 追加并入临时 sourcelist 的第三方 .list 绝对路径（支持 glob）
	ExtraLines   []string // 追加并入临时 sourcelist 的内联 deb 行
	PinRelease   string   // 非空时写入临时 preferences（如 "o=MySQL"，Pin-Priority 1001）
	LockTimeout  int      // DPkg::Lock::Timeout 秒数，默认 600
	SkipBaseOS   bool     // true 时临时 sourcelist 只含 ExtraLines/ExtraLists（用于第三方源快速预检）
}

// BaseOptionsForRegion chooses the default isolated APT repositories from the
// detected server egress region. Unknown regions intentionally use official
// repositories.
func BaseOptionsForRegion(regionCode string) Options {
	if regionCode == region.China {
		return Options{DebianMirror: DefaultDebianMirror, UbuntuMirror: DefaultUbuntuMirror}
	}
	return Options{}
}

// GuardedSystemShell 返回带 unattended-upgrades 存在性保护的 stop/start 包装 shell。
// body 无需自行 exit；包装器会捕获退出码、恢复 unattended-upgrades 后原样退出。
func GuardedSystemShell(body string) string {
	return unattendedStop + body + "; rc=$?; " + unattendedStart + "exit $rc"
}

// InstallShell 构造隔离的 apt-get update && apt-get install 脚本。
func (o Options) InstallShell(pkgs []string, allowDowngrade bool) string {
	if len(pkgs) == 0 || !safePkgTokens(pkgs) {
		return `echo "非法包名参数" >&2; exit 2`
	}
	flags := ""
	if allowDowngrade {
		flags = "--allow-downgrades "
	}
	body := o.updateWithFallbackShell() +
		"if [ $rc -eq 0 ]; then DEBIAN_FRONTEND=noninteractive apt-get $CLU_OPTS install -y " + flags + strings.Join(pkgs, " ") + "; rc=$?; fi"
	return o.setupShell() + unattendedStop + body + "; rm -rf \"$CLU_APT_DIR\"; " + unattendedStart + "exit $rc"
}

// UpdateShell 构造仅刷新索引的隔离脚本（用于配置第三方源后先验证源可达与签名有效）。
func (o Options) UpdateShell() string {
	return o.setupShell() + unattendedStop + o.updateWithFallbackShell() + `rm -rf "$CLU_APT_DIR"; ` + unattendedStart + "exit $rc"
}

func (o Options) updateWithFallbackShell() string {
	s := `DEBIAN_FRONTEND=noninteractive apt-get $CLU_OPTS update; rc=$?; `
	if !o.SkipBaseOS && (o.DebianMirror != "" || o.UbuntuMirror != "") {
		s += `if [ $rc -ne 0 ]; then echo "默认镜像源更新失败，回退官方 Debian/Ubuntu 源重试..." >&2; clu_write_official; DEBIAN_FRONTEND=noninteractive apt-get $CLU_OPTS update; rc=$?; fi; `
	}
	return s
}

// KeyDownloadShell 从候选 URL 逐个下载密钥并经 gpg --dearmor 写入目标 keyring，
// 校验输出非空、权限 0644；expectedFpr 非空时进一步校验密钥指纹。
func KeyDownloadShell(dest string, expectedFpr string, urls ...string) string {
	if !keyPathRe.MatchString(dest) {
		return `echo "非法 keyring 路径" >&2; exit 2`
	}
	var goodURLs []string
	for _, u := range urls {
		if keyURLRe.MatchString(u) {
			goodURLs = append(goodURLs, u)
		}
	}
	if len(goodURLs) == 0 {
		return `echo "无可用密钥 URL" >&2; exit 2`
	}
	var b strings.Builder
	quoted := make([]string, 0, len(goodURLs))
	for _, u := range goodURLs {
		quoted = append(quoted, shellQuote(u))
	}
	b.WriteString(`install -d -m 0755 $(dirname ` + dest + `) || exit 1; ok=0; for CLU_KU in ` + strings.Join(quoted, " ") + `; do `)
	b.WriteString(`if curl -fSL --retry 2 --connect-timeout 10 --max-time 60 -s "$CLU_KU" | gpg --batch --dearmor --yes -o ` + dest + `.tmp 2>/dev/null && [ -s ` + dest + `.tmp ]; then `)
	if expectedFpr != "" {
		b.WriteString(`if gpg --batch --show-keys --with-colons ` + dest + `.tmp 2>/dev/null | awk -F: '$1=="fpr"{print $10}' | grep -qx ` + shellQuote(expectedFpr) + `; then `)
	}
	b.WriteString(`mv ` + dest + `.tmp ` + dest + ` && chmod 0644 ` + dest + ` && ok=1`)
	if expectedFpr != "" {
		b.WriteString(`; fi`)
	}
	b.WriteString(`; fi; [ $ok -eq 1 ] && break; done; `)
	b.WriteString(`rm -f ` + dest + `.tmp; [ $ok -eq 1 ] || { echo "无法获取有效签名密钥" >&2; exit 1; }`)
	return b.String()
}

func (o Options) setupShell() string {
	lock := o.LockTimeout
	if lock <= 0 {
		lock = 600
	}
	dm := o.DebianMirror
	if dm != "" && !mirrorHostRe.MatchString(dm) {
		dm = ""
	}
	um := o.UbuntuMirror
	if um != "" && !mirrorHostRe.MatchString(um) {
		um = ""
	}
	var b strings.Builder
	b.WriteString(`CLU_APT_DIR=$(mktemp -d /tmp/clupanel-apt.XXXXXX) || exit 1; ` +
		`mkdir -p "$CLU_APT_DIR/lists/partial" "$CLU_APT_DIR/cache/archives/partial" && chmod -R 0755 "$CLU_APT_DIR"; ` +
		`CLU_LIST="$CLU_APT_DIR/sources.list"; ` +
		`CLU_OPTS="-o Dir::Etc::sourcelist=$CLU_LIST -o Dir::Etc::sourceparts=- -o Dir::State::Lists=$CLU_APT_DIR/lists -o Dir::Cache=$CLU_APT_DIR/cache -o APT::Get::List-Cleanup=0 -o DPkg::Lock::Timeout=` + strconv.Itoa(lock) + `"; `)
	b.WriteString(`CLU_OS=$(. /etc/os-release && echo "$ID"); CLU_CN=$(. /etc/os-release && echo "$VERSION_CODENAME"); `)
	baseFn := func(fnName, mDebian, mUbuntu string) string {
		s := fnName + `() { `
		if o.SkipBaseOS {
			s += `: > "$CLU_LIST"; `
		} else {
			s += `if [ "$CLU_OS" = debian ]; then ` +
				`CLU_M=` + shellQuote(mDebian) + `; [ -z "$CLU_M" ] && CLU_M="https://deb.debian.org/debian"; ` +
				`if [ -n ` + shellQuote(mDebian) + ` ]; then CLU_SEC="${CLU_M}-security"; else CLU_SEC="https://deb.debian.org/debian-security"; fi; ` +
				`{ echo "deb $CLU_M $CLU_CN main contrib non-free non-free-firmware"; echo "deb $CLU_M $CLU_CN-updates main contrib non-free non-free-firmware"; echo "deb $CLU_SEC $CLU_CN-security main contrib non-free non-free-firmware"; } > "$CLU_LIST"; ` +
				`else ` +
				`CLU_M=` + shellQuote(mUbuntu) + `; [ -z "$CLU_M" ] && CLU_M="http://archive.ubuntu.com/ubuntu"; ` +
				`{ echo "deb $CLU_M $CLU_CN main universe restricted multiverse"; echo "deb $CLU_M $CLU_CN-updates main universe restricted multiverse"; echo "deb $CLU_M $CLU_CN-security main universe restricted multiverse"; } > "$CLU_LIST"; ` +
				`fi; `
		}
		var files []string
		for _, f := range o.ExtraLists {
			if listPathRe.MatchString(f) {
				files = append(files, f)
			}
		}
		if len(files) > 0 {
			s += `for CLU_F in ` + strings.Join(files, " ") + `; do if [ -f "$CLU_F" ]; then cat "$CLU_F" >> "$CLU_LIST"; fi; done; `
		}
		for _, line := range o.ExtraLines {
			if repoLineRe.MatchString(line) {
				s += `echo ` + shellQuote(line) + ` >> "$CLU_LIST"; `
			}
		}
		return s + `}; `
	}
	b.WriteString(baseFn("clu_write_primary", dm, um))
	b.WriteString(baseFn("clu_write_official", "", ""))
	b.WriteString(`clu_write_primary; `)
	if o.PinRelease != "" && pinFieldRe.MatchString(o.PinRelease) {
		prefs := "Package: *\nPin: release " + o.PinRelease + "\nPin-Priority: 1001\n"
		b.WriteString(`printf '%s' ` + shellQuote(prefs) + ` > "$CLU_APT_DIR/prefs" && CLU_OPTS="$CLU_OPTS -o Dir::Etc::Preferences=$CLU_APT_DIR/prefs"; `)
	}
	return b.String()
}

func safePkgTokens(pkgs []string) bool {
	for _, p := range pkgs {
		if !pkgTokenRe.MatchString(p) || strings.HasPrefix(p, "-") {
			return false
		}
	}
	return true
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
