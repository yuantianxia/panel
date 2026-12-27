package appstore

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"cnb.cool/hanyuxin/panel/internal/aptrepo"
)

func testTemplateByKey(t *testing.T, key string) *Template {
	t.Helper()
	for i := range templates {
		if templates[i].Key == key {
			return &templates[i]
		}
	}
	t.Fatalf("template %s not found", key)
	return nil
}

func TestMysqlHelpers(t *testing.T) {
	vers := []AppVersion{{Version: "9.7.1"}, {Version: "8.4.13.1"}, {Version: "8.4.13.0"}, {Version: "8.0.46"}}
	if got := mysqlDefaultRepoVersion(vers); got != "8.4.13.1" {
		t.Fatalf("mysqlDefaultRepoVersion = %q, want 8.4.13.1", got)
	}
	if mysqlSortKey("8.4.13.1-1debian13") != "8.4.13.1" {
		t.Fatalf("mysqlSortKey strip suffix failed: %s", mysqlSortKey("8.4.13.1-1debian13"))
	}
	if mysqlSortKey("6:8.4.13.1-1") != "8.4.13.1" {
		t.Fatalf("mysqlSortKey strip epoch failed")
	}
	gz := func(body string) []byte {
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		_, _ = w.Write([]byte(body))
		_ = w.Close()
		return b.Bytes()
	}
	pkgs := "Package: mysql-community-server\nVersion: 8.4.13.1-1debian12\nArchitecture: amd64\n\nPackage: mysql-community-server-debug\nVersion: 8.4.99.0-1debian12\n\nPackage: mysql-common\nVersion: 8.4.13.1-1debian12\n"
	if got := mysqlServerVersionFromPackages(gz(pkgs)); got != "8.4.13.1-1debian12" {
		t.Fatalf("mysqlServerVersionFromPackages = %q", got)
	}
}

func TestThirdPartyRepositoriesFollowEgressRegion(t *testing.T) {
	original := regionCNForMirror
	t.Cleanup(func() { regionCNForMirror = original })

	regionCNForMirror = func() bool { return true }
	if got := mysqlRepoBases("auto", "debian"); len(got) != 2 || !strings.Contains(got[0], "mirrors.tuna.tsinghua.edu.cn") || !strings.Contains(got[1], "repo.mysql.com") {
		t.Fatalf("domestic MySQL candidates = %v", got)
	}
	if got := pgdgRepoCandidates("auto"); len(got) != 3 || !strings.Contains(got[0], "mirrors.aliyun.com") || !strings.Contains(got[2], "apt.postgresql.org") {
		t.Fatalf("domestic PGDG candidates = %v", got)
	}
	if got := pgdgKeyURLs("auto"); len(got) != 3 || !strings.Contains(got[0], "mirrors.aliyun.com") || !strings.Contains(got[2], "postgresql.org/media/keys") {
		t.Fatalf("domestic PGDG key candidates = %v", got)
	}
	if got, note := pgdgYumRepoBase("auto"); !strings.Contains(got, "mirrors.aliyun.com/postgresql/repos/yum") || !strings.Contains(note, "阿里云") {
		t.Fatalf("domestic PGDG yum source = %q (%s)", got, note)
	}
	if got, _ := pgdgYumRepoBase("tuna"); !strings.Contains(got, "download.postgresql.org") {
		t.Fatalf("unsupported explicit PGDG yum mirror should use official source: %q", got)
	}
	if got := mariadbRepoBases("auto"); len(got) != 3 || !strings.Contains(got[0], "mirrors.aliyun.com") || !strings.Contains(got[2], "deb.mariadb.org") {
		t.Fatalf("domestic MariaDB candidates = %v", got)
	}
	if got := nginxRepoCandidates("auto"); len(got) != 2 || !strings.Contains(got[0], "mirrors.ustc.edu.cn") || !strings.Contains(got[1], "nginx.org") {
		t.Fatalf("domestic Nginx candidates = %v", got)
	}
	if got := nginxPoolBaseCandidates("debian", "stable", "auto"); len(got) != 2 || !strings.Contains(got[0], "mirrors.ustc.edu.cn") || !strings.Contains(got[1], "nginx.org") {
		t.Fatalf("domestic Nginx package candidates = %v", got)
	}
	if got, note := mariadbYumRepoBase("11.8", "auto"); !strings.Contains(got, "mirrors.aliyun.com") || !strings.Contains(note, "阿里云") {
		t.Fatalf("domestic MariaDB yum source = %q (%s)", got, note)
	}

	regionCNForMirror = func() bool { return false }
	for _, tc := range []struct {
		name string
		got  []string
	}{
		{"MySQL", mysqlRepoBases("auto", "debian")},
		{"PGDG", pgdgRepoCandidates("auto")},
		{"MariaDB", mariadbRepoBases("auto")},
		{"Nginx", nginxRepoCandidates("auto")},
		{"Nginx package", nginxPoolBaseCandidates("debian", "stable", "auto")},
	} {
		if len(tc.got) != 1 || !strings.Contains(tc.got[0], "https://") {
			t.Errorf("overseas %s candidates = %v, want one official HTTPS source", tc.name, tc.got)
		}
		if strings.Contains(strings.Join(tc.got, " "), "mirrors.") {
			t.Errorf("overseas %s candidates include a mirror: %v", tc.name, tc.got)
		}
	}
	if got, note := mariadbYumRepoBase("11.8", "auto"); !strings.Contains(got, "yum.mariadb.org") || !strings.Contains(note, "官方") {
		t.Fatalf("overseas MariaDB yum source = %q (%s)", got, note)
	}
	if got, note := pgdgYumRepoBase("auto"); !strings.Contains(got, "download.postgresql.org") || !strings.Contains(note, "官方") {
		t.Fatalf("overseas PGDG yum source = %q (%s)", got, note)
	}
	if got := pgdgKeyURLs("official"); len(got) != 1 || !strings.Contains(got[0], "www.postgresql.org/media/keys") {
		t.Fatalf("explicit official PGDG key source = %v", got)
	}
}

func TestParsePGDGMajorVersions(t *testing.T) {
	raw := "Package: postgresql-12\nVersion: 12.20\n\nPackage: postgresql-17\nVersion: 17.6\n\nPackage: postgresql-17\nVersion: 17.5\n\nPackage: postgresql-18\nVersion: 18.0\n\nPackage: postgresql-19\nVersion: 19.0\n\nPackage: postgresql-client-17\nVersion: 17.6\n"
	var gzB bytes.Buffer
	gw := gzip.NewWriter(&gzB)
	_, _ = gw.Write([]byte(raw))
	_ = gw.Close()
	got := parsePGDGMajorVersions(gzB.Bytes())
	if len(got) != 3 || got[0].Version != "19" || got[1].Version != "18" || got[2].Version != "17" {
		t.Fatalf("unexpected PGDG versions: %+v", got)
	}
}

func TestFilterMariaDBVersionsForDistro(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/11.8/") || strings.Contains(r.URL.Path, "/rolling/") {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	got := filterMariaDBVersionsForDistro([]string{"10.11", "11.8", "rolling"}, srv.URL, "debian", "trixie")
	if strings.Join(got, ",") != "11.8,rolling" {
		t.Fatalf("filterMariaDBVersionsForDistro = %v", got)
	}
}

func TestGeneratedShellSyntaxAndRepoLines(t *testing.T) {
	lines := []string{
		"deb [signed-by=/usr/share/keyrings/mysql.gpg] https://mirrors.tuna.tsinghua.edu.cn/mysql/apt/debian trixie mysql-8.4-lts",
		"deb [signed-by=/usr/share/keyrings/redis-archive-keyring.gpg] https://packages.redis.io/deb trixie main",
		"deb [signed-by=/etc/apt/keyrings/mariadb-keyring.gpg] https://mirrors.aliyun.com/mariadb/repo/11.8/debian trixie main",
		"deb [signed-by=/etc/apt/keyrings/postgresql-pgdg.gpg] https://mirrors.aliyun.com/postgresql/repos/apt trixie-pgdg main",
		"deb [signed-by=/usr/share/keyrings/nginx_signing.gpg] https://mirrors.ustc.edu.cn/nginx/mainline/debian trixie nginx",
	}
	for _, line := range lines {
		out := aptrepo.Options{ExtraLines: []string{line}, SkipBaseOS: true}.UpdateShell()
		if !strings.Contains(out, line) {
			t.Fatalf("ExtraLines 被过滤丢失: %s", line)
		}
	}
	scripts := []string{
		repoLinesVerifyShell("/tmp/test-repo.list", lines, "测试源"),
	}
	for _, sc := range scripts {
		cmd := exec.Command("sh", "-n")
		cmd.Stdin = strings.NewReader(sc)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("sh -n 失败: %v\n%s\n%s", err, out, sc)
		}
	}
}

// TestOfficialReposLiveTrixie 在一次性 Debian 13 chroot 中实测：
// 保留全局过期 MySQL 坏源，验证各官方仓库配置与隔离安装全部成功。
// 需显式设置 CLUPANEL_LIVE_REPO_TEST=1 且 chroot 内存在 /etc/clupanel-live-chroot 标记。
func TestOfficialReposLiveTrixie(t *testing.T) {
	if os.Getenv("CLUPANEL_LIVE_REPO_TEST") != "1" || runtime.GOOS != "linux" {
		t.Skip("live test disabled")
	}
	if _, err := os.Stat("/etc/clupanel-live-chroot"); err != nil {
		t.Fatal("拒绝在宿主机执行：缺少 /etc/clupanel-live-chroot 标记")
	}
	run := func(label, script string) string {
		t.Helper()
		t.Logf(">>> %s", label)
		cmd := exec.Command("sh", "-c", script)
		cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
		var buf strings.Builder
		cmd.Stdout = writerFunc(func(p []byte) (int, error) {
			buf.Write(p)
			t.Logf("    %s", strings.TrimRight(string(p), "\n"))
			return len(p), nil
		})
		cmd.Stderr = cmd.Stdout
		start := time.Now()
		err := cmd.Run()
		t.Logf("<<< %s (err=%v, %s)", label, err, time.Since(start).Round(time.Second))
		if err != nil {
			t.Fatalf("%s 失败: %v", label, err)
		}
		return buf.String()
	}
	runAllowFail := func(label, script string) (string, error) {
		cmd := exec.Command("sh", "-c", script)
		out, err := cmd.CombinedOutput()
		t.Logf(">>> %s: err=%v, tail=%s", label, err, tailRepoStr(string(out), 500))
		return string(out), err
	}
	requireSelectedCandidate := func(label, contents string, candidates []string) {
		t.Helper()
		for _, candidate := range candidates {
			if candidate != "" && strings.Contains(contents, candidate) {
				return
			}
		}
		t.Fatalf("%s 未使用自动策略允许的仓库候选之一: candidates=%v contents=%s", label, candidates, contents)
	}

	osRel, _ := os.ReadFile("/etc/os-release")
	if !strings.Contains(string(osRel), "trixie") {
		t.Fatalf("测试环境不是 Debian 13 trixie: %s", osRel)
	}

	// 0. 复刻用户现场：残留 MySQL 2023 过期密钥 + 全局源导致普通 apt-get update 报 exit 100
	run("复刻过期 MySQL 密钥与坏源", `
set -e
curl -fSL -s https://repo.mysql.com/RPM-GPG-KEY-mysql-2023 | gpg --batch --dearmor --yes -o /tmp/expired-mysql.gpg
echo 'deb [signed-by=/tmp/expired-mysql.gpg] https://repo.mysql.com/apt/debian trixie mysql-8.0' > /etc/apt/sources.list.d/zz-legacy-broken.list
if [ ! -f /usr/sbin/policy-rc.d ]; then printf '#!/bin/sh\nexit 101\n' > /usr/sbin/policy-rc.d; chmod 0755 /usr/sbin/policy-rc.d; fi
`)
	badOut, badErr := runAllowFail("确认普通 apt-get update 因过期密钥失败", "apt-get -o Acquire::Retries=1 update 2>&1")
	if badErr == nil || !strings.Contains(badOut, "Expired") && !strings.Contains(badOut, "expired") {
		t.Fatalf("预期普通 apt-get update 因密钥过期失败，实际 err=%v out=%s", badErr, tailRepoStr(badOut, 800))
	}
	// 再模拟机器上残留的孤儿旧 mysql.list（指旧组件名/无效组件），后续清理逻辑只针对 mysql.list 而保留 zz-legacy-broken.list 验证隔离
	if err := os.WriteFile("/etc/apt/sources.list.d/mysql.list", []byte("deb [trusted=yes] https://repo.mysql.com/apt/debian trixie mysql-8.0\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. MariaDB：版本清单过滤 trixie 不支持的目录 + 官方源验签配置
	mdTpl := testTemplateByKey(t, "mariadb")
	mdList, err := mdTpl.VersionList()
	if err != nil {
		t.Fatalf("MariaDB VersionList: %v", err)
	}
	mdVers := map[string]bool{}
	for _, v := range mdList {
		mdVers[v.Version] = true
	}
	t.Logf("MariaDB 可选版本: %+v", mdList)
	if !mdVers["11.8"] || mdVers["10.11"] || mdVers["11.4"] {
		t.Fatalf("MariaDB trixie 版本过滤异常: 11.8=%v 10.11=%v 11.4=%v", mdVers["11.8"], mdVers["10.11"], mdVers["11.4"])
	}
	pre, pk, _, _, _, err := mdTpl.PkgInstallVer("11.8", "apt", "auto")
	if err != nil {
		t.Fatal(err)
	}
	for i, st := range pre {
		run("MariaDB pre #"+strconv.Itoa(i+1), st)
	}
	mdOpt := pkgBaseOptions("auto")
	mdOpt.ExtraLists = pkgThirdPartyLists("mariadb")
	mdOpt.PinRelease = "o=MariaDB"
	outMDList := run("检查 MariaDB 源符合出口地域策略", "cat "+mariadbListPath)
	mdAllowed := make([]string, 0, 3)
	for _, base := range mariadbRepoCandidates("11.8", "auto") {
		mdAllowed = append(mdAllowed, strings.TrimRight(base, "/")+"/debian")
	}
	requireSelectedCandidate("MariaDB", outMDList, mdAllowed)
	run("MariaDB 11.8 隔离安装", mdOpt.InstallShell(pk, true))
	run("验证 mariadb 版本", "mariadb --version")
	run("清理 MariaDB 以便安装 MySQL", "DEBIAN_FRONTEND=noninteractive apt-get -o Dir::Etc::sourcelist=/dev/null -o Dir::Etc::sourceparts=- purge -y 'mariadb-*' && DEBIAN_FRONTEND=noninteractive apt-get -o Dir::Etc::sourcelist=/dev/null -o Dir::Etc::sourceparts=- autoremove -y && rm -rf /var/lib/mysql /etc/mysql /etc/apt/sources.list.d/mariadb-org.list")

	// 2. Redis：新密钥 + 官方源安装
	rdTpl := testTemplateByKey(t, "redis-pkg")
	rdList, _ := rdTpl.VersionList()
	rdVer := ""
	for _, v := range rdList {
		if v.Version != "distro" {
			rdVer = v.Version
			break
		}
	}
	if rdVer == "" {
		t.Fatal("Redis VersionList 为空")
	}
	runTemplateInstall := func(label, key, ver string) {
		tpl := testTemplateByKey(t, key)
		pre, pk, post, unit, note, err := tpl.PkgInstallVer(ver, "apt", "auto")
		if err != nil {
			t.Fatalf("%s PkgInstallVer(%s): %v", key, ver, err)
		}
		t.Logf("%s: ver=%s pkgs=%v unit=%s note=%s", label, ver, pk, unit, note)
		for i, s := range pre {
			run(label+" pre #"+strconv.Itoa(i+1), s)
		}
		if len(pk) > 0 {
			opt := pkgBaseOptions("auto")
			opt.ExtraLists = pkgThirdPartyLists(key)
			switch key {
			case "mysql":
				opt.PinRelease = "o=MySQL"
			case "mariadb":
				opt.PinRelease = "o=MariaDB"
			case "postgresql-pkg":
				opt.PinRelease = "o=apt.postgresql.org"
			}
			run(label+" 隔离安装", opt.InstallShell(pk, true))
		}
		for _, s := range post {
			_, _ = exec.Command("sh", "-c", s).CombinedOutput()
		}
	}
	runTemplateInstall("Redis", "redis-pkg", rdVer)
	run("验证 redis-server 版本", "redis-server --version")

	// 3. PostgreSQL：PGDG 仓库安装
	pgTpl := testTemplateByKey(t, "postgresql-pkg")
	pgList, err := pgTpl.VersionList()
	if err != nil || len(pgList) < 2 {
		t.Fatalf("PG VersionList 异常: %v %+v", err, pgList)
	}
	pgVer := pgList[1].Version
	runTemplateInstall("PostgreSQL", "postgresql-pkg", pgVer)
	run("验证 postgres 版本", "/usr/lib/postgresql/"+pgVer+"/bin/postgres --version")

	// 4. Nginx：精确版本 deb 下载 + 隔离依赖安装
	ngTpl := testTemplateByKey(t, "nginx-pkg")
	ngList, err := ngTpl.VersionList()
	if err != nil || len(ngList) < 2 {
		t.Fatalf("Nginx VersionList 异常: %v", err)
	}
	ngVer := ngList[1].Version
	runTemplateInstall("Nginx", "nginx-pkg", ngVer)
	run("验证 nginx 版本", "nginx -v 2>&1")

	// 5b. Sury 与 Docker 按服务器出口地域选择候选，并在首个可用源停止。
	suryBases := []string{"https://packages.sury.org/php"}
	suryKeyURLs := []string{"https://packages.sury.org/php/apt.gpg"}
	if regionCNForMirror() {
		suryBases = append([]string{"https://mirrors.ustc.edu.cn/sury/php"}, suryBases...)
		suryKeyURLs = append([]string{"https://mirrors.ustc.edu.cn/sury/php/apt.gpg"}, suryKeyURLs...)
	}
	suryLines := make([]string, 0, len(suryBases))
	for _, base := range suryBases {
		suryLines = append(suryLines, "deb [signed-by=/usr/share/keyrings/sury-php.gpg] "+base+" trixie main")
	}
	run("PHP Sury 密钥与源配置预检",
		aptrepo.KeyDownloadShell("/usr/share/keyrings/sury-php.gpg", "15058500A0235D97F5D10063B188E2B695BD4743", suryKeyURLs...)+
			"; "+repoLinesVerifyShell("/etc/apt/sources.list.d/sury-php.list", suryLines, "Sury PHP 仓库"))
	outSury := run("检查 Sury 源符合出口地域策略", "cat /etc/apt/sources.list.d/sury-php.list")
	requireSelectedCandidate("Sury PHP", outSury, suryBases)

	dockerBases := []string{"https://download.docker.com/linux/debian"}
	dockerKeyURLs := []string{"https://download.docker.com/linux/debian/gpg"}
	if regionCNForMirror() {
		dockerBases = append([]string{"https://mirrors.aliyun.com/docker-ce/linux/debian"}, dockerBases...)
		dockerKeyURLs = append([]string{"https://mirrors.aliyun.com/docker-ce/linux/debian/gpg"}, dockerKeyURLs...)
	}
	dockerLines := make([]string, 0, len(dockerBases))
	for _, base := range dockerBases {
		dockerLines = append(dockerLines, "deb [arch=amd64 signed-by=/etc/apt/keyrings/docker.gpg] "+base+" trixie stable")
	}
	run("Docker 密钥与源配置预检",
		aptrepo.KeyDownloadShell("/etc/apt/keyrings/docker.gpg", "", dockerKeyURLs...)+
			"; "+repoLinesVerifyShell("/etc/apt/sources.list.d/docker.list", dockerLines, "Docker 仓库"))
	outDocker := run("检查 Docker 源符合出口地域策略", "cat /etc/apt/sources.list.d/docker.list")
	requireSelectedCandidate("Docker", outDocker, dockerBases)

	// 5. MySQL：默认版本（8.4 LTS）经官方仓库安装，且全局过期坏源仍在
	myTpl := testTemplateByKey(t, "mysql")
	myVers, err := myTpl.VersionList()
	if err != nil {
		t.Fatal(err)
	}
	run("写入 chroot MySQL 测试端口配置", "mkdir -p /etc/mysql/mysql.conf.d && printf '[mysqld]\\nport=13306\\nmysqlx=OFF\\n' > /etc/mysql/mysql.conf.d/zz-clupanel-chroot-test.cnf")
	dv := mysqlDefaultRepoVersion(myVers)
	if !strings.HasPrefix(dv, "8.4.") {
		t.Fatalf("默认 MySQL 版本非 8.4 LTS: %q (list=%+v)", dv, myVers)
	}
	runTemplateInstall("MySQL 默认 8.4 LTS", "mysql", dv)
	outMyList := run("检查 MySQL 源符合出口地域策略", "cat "+mysqlListPath)
	requireSelectedCandidate("MySQL", outMyList, mysqlRepoBases("auto", "debian"))
	run("验证 mysqld 版本与 keyring 指纹", `mysqld --version; gpg --batch --show-keys --with-colons /usr/share/keyrings/mysql.gpg | awk -F: '$1=="fpr"{print $10}'`)
	if _, err := os.Stat("/etc/apt/sources.list.d/mysql.list"); !os.IsNotExist(err) {
		t.Fatalf("旧 mysql.list 未清理: err=%v", err)
	}

	// 6. 全程保留全局过期坏源 zz-legacy-broken.list，证明普通 apt-get update 仍失败但上述安装均成功
	_, stillBad := runAllowFail("安装后确认全局坏源仍存在", "apt-get update 2>&1")
	if stillBad == nil {
		t.Fatal("zz-legacy-broken.list 本应持续使全局 apt-get update 失败")
	}
	if out, err := exec.Command("sh", "-c", "ls -d /tmp/clupanel-apt.* 2>/dev/null").CombinedOutput(); err == nil && strings.TrimSpace(string(out)) != "" {
		t.Fatalf("临时 apt 目录未清理: %s", out)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func tailRepoStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

func TestRepoLinesVerifyShellStopsOnFirstWorkingMirror(t *testing.T) {
	if runtime.GOOS != "linux" || exec.Command("sh", "-c", "true").Run() != nil {
		t.Skip("需要 Linux sh 环境")
	}
	dir := t.TempDir()
	fakeApt := dir + "/apt-get"
	script := "#!/bin/sh\n" +
		"for a in \"$@\"; do case \"$a\" in Dir::Etc::sourcelist=*) f=${a#Dir::Etc::sourcelist=};; esac; done\n" +
		"if grep -q 'bad1.example' \"$f\"; then exit 100; fi\n" +
		"if grep -q 'bad2.example' \"$f\"; then exit 100; fi\n" +
		"exit 0\n"
	if err := os.WriteFile(fakeApt, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	listFile := dir + "/test.list"
	sc := "PATH=" + dir + ":$PATH; " + repoLinesVerifyShell(listFile, []string{
		"deb https://bad1.example/repo trixie main",
		"deb https://bad2.example/repo trixie main",
		"deb https://good.example/repo trixie main",
	}, "测试源")
	if out, err := exec.Command("sh", "-c", sc).CombinedOutput(); err != nil {
		t.Fatalf("verify shell failed: %v\n%s", err, out)
	}
	content, err := os.ReadFile(listFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "https://good.example/repo") {
		t.Fatalf("未停在第一个可用候选源: %s", content)
	}
}
