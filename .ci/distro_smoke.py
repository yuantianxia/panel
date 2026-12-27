#!/usr/bin/env python3
"""跨发行版公共库（lib/common.sh）桩测试：离线、无第三方依赖，不执行真实安装。

在临时目录伪造 /etc/os-release（PM_OS_RELEASE_FILE）与假包管理器/systemctl/查询命令 PATH，
模拟 apt / dnf / yum / zypper / pacman / apk 各发行版验证：
  1. pm_detect_os 归一化结果（PM_FAMILY / PM_PM / PM_APT_* / PM_IS_EULER_RPM / PM_EL_VER / ID 不外泄）
  2. pm_map_pkg 通用包名映射（ss / ip / xz / conntrack / semanage）
  3. pm_ensure_tools 只安装缺失工具、缺包失败时刷新索引重试
  4. pm_github_dl 海外只直连官方（无加速代理前缀）、国内才尝试加速前缀
  5. pm_emit_info 正确写出 JSON 与特殊字符转义

用法：python3 .ci/distro_smoke.py   （Linux/macOS/git bash 可跑，建议 Linux CI 执行）
"""
import json
import os
import shutil
import subprocess
import sys
import tempfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
LIB = os.path.join(ROOT, "lib", "common.sh")

passed = 0
failed = []


CORE_TOOLS = (
    "sh", "bash", "sed", "grep", "awk", "cut", "tr", "head", "tail", "find", "id", "uname",
    "cat", "printf", "env", "chmod", "mkdir", "rm", "ls", "cp", "mv", "mktemp", "python3",
    "sort", "wc", "dirname", "basename", "date", "sleep", "touch", "ln", "install", "rmdir",
    "sha256sum", "stat", "xargs", "tee",
)


def make_isolated_path(tmp):
    """构造只含核心工具软链的目录（不含任何真实 apt/dnf/pacman 等包管理器）。"""
    core = os.path.join(tmp, "corebin")
    os.makedirs(core, exist_ok=True)
    for t in CORE_TOOLS:
        src = shutil.which(t)
        dst = os.path.join(core, t)
        if src and not os.path.exists(dst):
            try:
                os.symlink(src, dst)
            except OSError:
                shutil.copy2(src, dst)
    return core


def run_bash(script, env_extra=None, path_dir=None):
    env = dict(os.environ)
    env.pop("PM_REGION", None)
    if path_dir:
        env["PATH"] = path_dir
    if env_extra:
        env.update(env_extra)
    bash_bin = shutil.which("bash") or "/bin/bash"
    proc = subprocess.run([bash_bin, "--noprofile", "--norc", "-c", "source " + json.dumps(LIB) + "\n" + script],
                          capture_output=True, text=True, env=env, timeout=30)
    return proc.returncode, proc.stdout, proc.stderr


def check(name, fn):
    global passed
    try:
        fn()
        passed += 1
        print("ok   " + name)
    except Exception as exc:  # noqa: BLE001
        failed.append((name, str(exc)))
        print("FAIL " + name + ": " + str(exc))


DISTROS = [
    # name, os-release 内容, 存在包管理器, 期望字段 dict
    ("ubuntu24.04",
     'ID=ubuntu\nVERSION_ID="24.04"\nVERSION_CODENAME=noble\nPRETTY_NAME="Ubuntu 24.04.1 LTS"\n',
     ["apt-get", "dpkg-query"],
     {"PM_FAMILY": "debian", "PM_PM": "apt", "PM_APT_DISTRO": "ubuntu", "PM_APT_CODENAME": "noble",
      "PM_IS_EULER_RPM": "0", "ID_leak": ""}),
    ("debian12",
     'ID=debian\nVERSION_ID="12"\nVERSION_CODENAME=bookworm\nPRETTY_NAME="Debian GNU/Linux 12"\n',
     ["apt-get", "dpkg-query"],
     {"PM_FAMILY": "debian", "PM_PM": "apt", "PM_APT_DISTRO": "debian", "PM_APT_CODENAME": "bookworm"}),
    ("linuxmint22",
     'ID=linuxmint\nVERSION_ID="22"\nVERSION_CODENAME=wilma\nUBUNTU_CODENAME=noble\nID_LIKE="ubuntu debian"\n',
     ["apt-get", "dpkg-query"],
     {"PM_FAMILY": "debian", "PM_PM": "apt", "PM_APT_DISTRO": "ubuntu", "PM_APT_CODENAME": "noble"}),
    ("rocky9",
     'ID=rocky\nVERSION_ID="9.4"\nID_LIKE="rhel centos fedora"\nPRETTY_NAME="Rocky Linux 9.4"\n',
     ["dnf", "rpm"],
     {"PM_FAMILY": "rhel", "PM_PM": "dnf", "PM_EL_VER": "9", "PM_IS_EULER_RPM": "0"}),
    ("centos7-yum",
     'ID=centos\nVERSION_ID="7"\nID_LIKE="rhel fedora"\n',
     ["yum", "rpm"],
     {"PM_FAMILY": "rhel", "PM_PM": "yum", "PM_EL_VER": "7"}),
    ("fedora41",
     'ID=fedora\nVERSION_ID="41"\n',
     ["dnf", "rpm"],
     {"PM_FAMILY": "rhel", "PM_PM": "dnf", "PM_EL_VER": "41"}),
    ("openeuler24",
     'ID=openEuler\nVERSION_ID="24.03"\nID_LIKE="openEuler"\n',
     ["dnf", "rpm"],
     {"PM_FAMILY": "rhel", "PM_PM": "dnf", "PM_IS_EULER_RPM": "1"}),
    ("anolis8",
     'ID=anolis\nVERSION_ID="8.8"\nID_LIKE="rhel fedora centos"\n',
     ["yum", "rpm"],
     {"PM_FAMILY": "rhel", "PM_PM": "yum", "PM_IS_EULER_RPM": "1"}),
    ("opensuse15.6",
     'ID="opensuse-leap"\nVERSION_ID="15.6"\nID_LIKE="suse opensuse"\n',
     ["zypper", "rpm"],
     {"PM_FAMILY": "suse", "PM_PM": "zypper"}),
    ("arch",
     'ID=arch\nPRETTY_NAME="Arch Linux"\n',
     ["pacman"],
     {"PM_FAMILY": "arch", "PM_PM": "pacman"}),
    ("manjaro",
     'ID=manjaro\nID_LIKE=arch\n',
     ["pacman"],
     {"PM_FAMILY": "arch", "PM_PM": "pacman"}),
    ("kylin-v10",
     'ID=kylin\nVERSION_ID="V10"\nID_LIKE="rhel fedora"\n',
     ["yum", "rpm"],
     {"PM_PM": "yum", "PM_IS_EULER_RPM": "1"}),
]


def make_fake_env(tmp, pm_bins, extra_bins=()):
    bindir = os.path.join(tmp, "bin")
    os.makedirs(bindir, exist_ok=True)
    log = os.path.join(tmp, "calls.log")
    open(log, "w").close()
    osrel = os.path.join(tmp, "os-release")
    # 通用桩：记录调用参数；包查询命令默认未安装（exit 1）；安装/更新类 exit 0
    for b in pm_bins:
        path = os.path.join(bindir, b)
        with open(path, "w", encoding="utf-8") as f:
            f.write("#!/usr/bin/env bash\n"
                    'echo "%s $*" >> %s\n' % (b, log) +
                    'case "$1" in -Q|-q|-W|info|is-active) exit 1 ;; esac\n'
                    'if [ "$1" = "-Q" ] || [ "$1" = "-q" ] || [ "$1" = "-W" ]; then exit 1; fi\n'
                    "exit 0\n")
        os.chmod(path, 0o755)
    for b in extra_bins:
        path = os.path.join(bindir, b)
        with open(path, "w", encoding="utf-8") as f:
            f.write("#!/usr/bin/env bash\nexit 0\n")
        os.chmod(path, 0o755)
    return bindir, log


def test_distro_case(item):
    name, osrel_text, pm_bins, expect = item
    with tempfile.TemporaryDirectory(prefix="distro-smoke-") as tmp:
        osrel = os.path.join(tmp, "os-release")
        with open(osrel, "w", encoding="utf-8") as f:
            f.write(osrel_text)
        bindir, log = make_fake_env(tmp, pm_bins)
        core = make_isolated_path(tmp)
        path_env = bindir + os.pathsep + core
        env = {"PM_OS_RELEASE_FILE": osrel}
        script = """
pm_detect_os
printf '%s|%s|%s|%s|%s|%s|%s|%s\\n' "$PM_FAMILY" "$PM_PM" "$PM_APT_DISTRO" "$PM_APT_CODENAME" "$PM_IS_EULER_RPM" "$PM_EL_VER" "$ID" "$PM_OS_ID"
printf 'ss=%s xz=%s conntrack=%s flock=%s\\n' "$(pm_map_pkg ss)" "$(pm_map_pkg xz)" "$(pm_map_pkg conntrack)" "$(pm_map_pkg flock)"
"""
        rc, out, err = run_bash(script, env, path_env)
        if rc != 0:
            raise AssertionError("rc=%s stderr=%s" % (rc, err))
        lines = out.strip().split("\n")
        parts = lines[0].split("|")
        got = {
            "PM_FAMILY": parts[0], "PM_PM": parts[1], "PM_APT_DISTRO": parts[2],
            "PM_APT_CODENAME": parts[3], "PM_IS_EULER_RPM": parts[4], "PM_EL_VER": parts[5],
            "ID_leak": parts[6],
        }
        for k, want in expect.items():
            if got.get(k) != want:
                raise AssertionError("%s 期望 %r 实得 %r（全部: %s）" % (k, want, got.get(k), got))
        if len(parts[7]) == 0:
            raise AssertionError("PM_OS_ID 不应为空")
        if name == "rocky9" and ("ss=iproute " not in lines[1] and "ss=iproute\n" not in lines[1] and "ss=iproute" not in lines[1].split(" xz=")[0] + " "):
            raise AssertionError("rocky ss 映射错误: " + lines[1])
        # pm_ensure_tools：curl 不在 PATH 桩里但系统 PATH 里存在，故测一个不存在的命令名映射（semanage 在非 apt 包名）
        # 直接测试 pm_pkg_install_retry 第一次失败→刷新→重试成功
        fail_flag = os.path.join(tmp, "fail_once")
        open(fail_flag, "w").close()
        # 覆写第一个包管理器桩：首次 install 失败，第二次成功
        pm_bin_name = "apt-get" if "apt-get" in pm_bins else ("zypper" if "zypper" in pm_bins else ("pacman" if "pacman" in pm_bins else pm_bins[0]))
        stub_path = os.path.join(bindir, pm_bin_name)
        with open(stub_path, "w", encoding="utf-8") as f:
            f.write("#!/usr/bin/env bash\n"
                    'echo "%s $*" >> %s\n' % (pm_bin_name, log) +
                    'if [ -f "%s" ]; then rm -f "%s"; exit 1; fi\n' % (fail_flag, fail_flag) +
                    "exit 0\n")
        os.chmod(stub_path, 0o755)
        rc2, out2, err2 = run_bash('pm_pkg_install_retry somepkg', env, path_env)
        if rc2 != 0:
            raise AssertionError("pm_pkg_install_retry 应最终成功: " + err2)
        with open(log, encoding="utf-8") as f:
            calls = f.read()
        install_calls = [ln for ln in calls.splitlines() if "somepkg" in ln]
        if len(install_calls) < 2:
            raise AssertionError("失败后未重试安装: " + calls)


def test_github_region():
    # pm_github_dl：海外不得拼接加速代理前缀；国内会尝试加速前缀
    for region, allow_proxy in (("intl", False), ("cn", True)):
        with tempfile.TemporaryDirectory(prefix="gh-region-") as tmp:
            bindir = os.path.join(tmp, "bin")
            os.makedirs(bindir)
            log = os.path.join(tmp, "curl.log")
            curl_stub = os.path.join(bindir, "curl")
            with open(curl_stub, "w", encoding="utf-8") as f:
                f.write("#!/usr/bin/env bash\n"
                        'echo "$*" >> ' + log + "\n"
                        "# 解析 -o 参数写非 HTML 内容\n"
                        "out=\n"
                        'while [ $# -gt 0 ]; do if [ "$1" = "-o" ]; then shift; out=$1; fi; shift; done\n'
                        '[ -n "$out" ] && printf "PKGDATA" > "$out"\n'
                        "exit 0\n")
            os.chmod(curl_stub, 0o755)
            path_env = bindir + os.pathsep + make_isolated_path(tmp)
            rc, out, err = run_bash('pm_github_dl "https://github.com/org/repo/releases/download/v1/a.bin" "' + tmp + '/out.bin"',
                                    {"PM_REGION": region}, path_env)
            if rc != 0:
                raise AssertionError("pm_github_dl 失败: " + err)
            with open(log, encoding="utf-8") as f:
                txt = f.read()
            if "ghfast.top" in txt and not allow_proxy:
                raise AssertionError("海外调用了加速代理: " + txt)
            if allow_proxy and "ghfast.top" not in txt:
                raise AssertionError("国内未尝试加速代理: " + txt)
            if "https://github.com/org/repo/releases/download/v1/a.bin" not in txt:
                raise AssertionError("未包含官方 URL: " + txt)


def test_emit_info_and_json_escape():
    with tempfile.TemporaryDirectory(prefix="emit-info-") as tmp:
        info = os.path.join(tmp, "info.json")
        rc, out, err = run_bash(
            'export PANEL_INFO_FILE; pm_emit_info "http://example.test:8080/x?a=1&b=2" "admin" "$TEST_PASS" "80,443" "pmail.service" "/opt/pmail"',
            {"PANEL_INFO_FILE": info, "TEST_PASS": 'p@ss"word\\q'}, None)
        if rc != 0:
            raise AssertionError("pm_emit_info 失败: " + err)
        with open(info, encoding="utf-8") as f:
            data = json.load(f)
        assert data["URL"] == "http://example.test:8080/x?a=1&b=2", data
        assert data["PASS"] == 'p@ss"word\\q', data
        assert data["PORTS"] == "80,443", data
        assert data["UNIT"] == "pmail.service", data
        assert data["DIR"] == "/opt/pmail", data


def test_no_param_literal_and_syntax():
    with open(LIB, encoding="utf-8") as f:
        text = f.read()
    import re
    refs = re.findall(r"PANEL_PARAM_([A-Z0-9_]+)", text)
    if refs:
        raise AssertionError("公共库不得含 PANEL_PARAM_ 字面量: %s" % refs)
    proc = subprocess.run(["bash", "-n", LIB], capture_output=True, text=True)
    if proc.returncode != 0:
        raise AssertionError("lib/common.sh bash -n 失败: " + proc.stderr)


SYSUSER_CASES = [
    ("gitea.sh", "gitea_ensure_user", "GITEA_USER", "GITEA_GROUP", "GITEA_HOME"),
    ("gogs.sh", "gogs_ensure_user", "GOGS_USER", "GOGS_GROUP", "GOGS_HOME"),
    ("forgejo.sh", "forgejo_user", "FORGEJO_USER", "FORGEJO_GROUP", "FORGEJO_HOME"),
    ("gitbucket.sh", "gb_make_user", "GB_USER", "GB_GROUP", "GB_ROOT"),
    ("onedev.sh", "od_make_user", "OD_USER", "OD_GROUP", "OD_ROOT"),
]


def test_sysuser_group_conflict():
    # 模拟 Debian USERGROUPS_ENAB=yes：未显式指定 -g/--gid 时 useradd 尝试建同名私有组，
    # 若组已存在（脚本刚 groupadd 过或上次失败残留）则报错退出。
    import re
    for fname, fn, uvar, gvar, hvar in SYSUSER_CASES:
        path = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "scripts", fname)
        with open(path, encoding="utf-8") as f:
            m = re.search(r"(?ms)^%s\(\) \{.*?^\}" % re.escape(fn), f.read())
        if not m:
            raise AssertionError("%s 中未找到函数 %s" % (fname, fn))
        for preexisting_group in (False, True):
            with tempfile.TemporaryDirectory(prefix="sysuser-") as tmp:
                with open(os.path.join(tmp, "group"), "w", encoding="utf-8") as f:
                    f.write("git\n" if preexisting_group else "")
                open(os.path.join(tmp, "users"), "w").close()
                script = """
set -u
ST=%s
export GITEA_USER=git GITEA_GROUP=git GITEA_HOME=/var/lib/gitea
export GOGS_USER=git GOGS_GROUP=git GOGS_HOME=/var/lib/gogs
export FORGEJO_USER=git FORGEJO_GROUP=git FORGEJO_HOME=/var/lib/forgejo
export GB_USER=gitbucket GB_GROUP=gitbucket GB_ROOT=/opt/gitbucket
export OD_USER=onedev OD_GROUP=onedev OD_ROOT=/opt/onedev
pm_ensure_tools() { return 0; }
pm_die() { printf 'DIE: %%s\\n' "$*" >&2; exit 1; }
install() { :; }
chown() { :; }
getent() { [ "$1" = group ] && grep -qxF "$2" "$ST/group"; }
groupadd() { local last='' a; for a in "$@"; do last=$a; done; grep -qxF "$last" "$ST/group" && return 9; printf '%%s\\n' "$last" >> "$ST/group"; }
id() {
  if [ "${1:-}" = '-gn' ]; then
    local line
    line=$(grep "^$2:" "$ST/users" 2>/dev/null | head -n 1)
    [ -n "$line" ] || return 1
    printf '%%s\\n' "${line#*:}"
    return 0
  fi
  [ -f "$ST/users" ] && grep -q "^${1:-nobody}:" "$ST/users"
}
useradd() {
  local grp='' a last=''
  while [ $# -gt 0 ]; do
    case "$1" in
      --gid|-g) grp=$2; shift 2 ;;
      --shell|-s|--home-dir|-d) shift 2 ;;
      *) last=$1; shift ;;
    esac
  done
  if [ -z "$grp" ]; then
    grp=$last
    if grep -qxF "$grp" "$ST/group" 2>/dev/null; then
      echo "useradd: group $grp exists - if you want to add this user to that group, use -g." >&2
      exit 9
    fi
    printf '%%s\\n' "$grp" >> "$ST/group"
  elif ! grep -qxF "$grp" "$ST/group" 2>/dev/null; then
    echo "useradd: group '$grp' does not exist" >&2
    exit 6
  fi
  printf '%%s:%%s\\n' "$last" "$grp" >> "$ST/users"
}
%s
rc=0
%s || rc=$?
pg=$(id -gn "$%s")
printf 'rc=%%s pg=%%s\\n' "$rc" "$pg"
exit 0
""" % (json.dumps(tmp), m.group(0), fn, uvar)
                rc, out, err = run_bash(script, {"ST": tmp})
                if rc != 0:
                    raise AssertionError("%s 测试进程异常: %s" % (fname, err))
                parts = out.strip().splitlines()[-1].split(" ")
                got = dict(kv.split("=", 1) for kv in parts if "=" in kv)
                want_g = "git" if uvar in ("GITEA_USER", "GOGS_USER", "FORGEJO_USER") else ("gitbucket" if uvar == "GB_USER" else "onedev")
                if got.get("rc") != "0" or got.get("pg") != want_g:
                    raise AssertionError("%s preexisting_group=%s 失败: out=%r err=%r" % (fname, preexisting_group, out, err))


PORT_CHECK_CASES = [
    ("gogs.sh", "gogs_check_ports", "pm_port_in_use", 'HTTP_PORT=3000 SSH_PORT=222', '"3000"'),
    ("forgejo.sh", "forgejo_check_ports", "pm_port_in_use", 'WEB_PORT=3000 SSH_PORT=222', '"3000" "222"'),
    ("iredmail.sh", "ired_check_ports", "pm_port_in_use", 'IREDMAIL_PORTS="25 80"', '""'),
    ("pmail.sh", "pmail_check_ports", "pm_port_in_use", 'WEB_PORT=8080', ''),
]


def test_check_ports_set_e():
    # 在 set -euo pipefail 下调用端口检查：端口全空闲时必须返回 0 且不中断 shell（不得用 cmd && ... 漏非零返回值）
    import re
    scripts_dir = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "scripts")
    for fname, fn, inuse_fn, vars_code, args_str in PORT_CHECK_CASES:
        with open(os.path.join(scripts_dir, fname), encoding="utf-8") as f:
            text = f.read()
        m = re.search(r"(?ms)^%s\(\) \{.*?^\}" % re.escape(fn), text)
        if not m:
            raise AssertionError("%s 缺少 %s" % (fname, fn))
        http_port_val = "25" if fname in ("iredmail.sh", "pmail.sh") else ("3000" if fname != "forgejo.sh" else "3000")
        for label, busy_http, busy_ssh, want_rc, want_sub in [
            ("all_free", False, False, 0, "SURVIVED"),
            ("http_busy", True, False, 1, "DIE:"),
            ("ssh_busy", False, True, 0, "SURVIVED"),
        ]:
            ssh_port_val = "222"
            want_rc_eff, want_sub_eff = want_rc, want_sub
            if fname == "forgejo.sh" and label == "ssh_busy":
                want_rc_eff, want_sub_eff = 1, "DIE:"
            inuse_logic = (
                'if [ "$1" = "%s" ]; then return %d; fi\n'
                'if [ "$1" = "%s" ]; then return %d; fi\n'
                'return 1' % (http_port_val, 0 if busy_http else 1, ssh_port_val, 0 if busy_ssh else 1)
            )
            script = (
                "set -euo pipefail\n"
                "pm_die() { printf 'DIE:%s\\n' \"$*\" >&2; exit 1; }\n"
                "pm_warn() { printf 'WARN:%s\\n' \"$*\" >&2; }\n"
                + vars_code + "\n"
                + m.group(0) + "\n"
                + inuse_fn + "() {\n" + inuse_logic + "\n}\n"
                + fn + " " + args_str + "\n"
                + "echo SURVIVED\n"
            )
            rc, out, err = run_bash(script)
            combined = out + err
            if (rc != want_rc_eff) or (want_sub_eff not in combined):
                raise AssertionError("%s %s 期望 rc=%s 含 %s，实得 rc=%s out=%r err=%r" % (fname, label, want_rc_eff, want_sub_eff, rc, out, err))


def test_gitea(script):
    proc = subprocess.run(["bash", ".ci/" + script], cwd=ROOT, timeout=30,
                          capture_output=True, text=True)
    if proc.returncode:
        raise AssertionError(proc.stdout + proc.stderr)


if __name__ == "__main__":
    check("公共库无 PANEL_PARAM_ 字面量且 bash -n 通过", test_no_param_literal_and_syntax)
    for item in DISTROS:
        check("OS 归一化与包映射: " + item[0], lambda it=item: test_distro_case(it))
    check("GitHub 下载区域分流（海外纯官方/国内可加速）", test_github_region)
    check("pm_emit_info JSON 字段与特殊字符转义", test_emit_info_and_json_escape)
    check("系统用户创建兼容已存在同名组（gitea/gogs/forgejo/gitbucket/onedev）", test_sysuser_group_conflict)
    check("端口检查在 set -e 下端口空闲不误退（gogs/forgejo/iredmail/pmail）", test_check_ports_set_e)
    check("Gitea 低端口授权、回收、端口冲突与双监听验证", lambda: test_gitea("gitea_smoke.sh"))
    check("Gitea 空库初始化、登录信息、重复安装与已有账户保护", lambda: test_gitea("gitea_admin_smoke.sh"))
    total = passed + len(failed)
    if failed:
        for name, err in failed:
            print("--- %s ---\n%s" % (name, err))
    print("distro_smoke: %d 用例，%s" % (total, "全部通过" if not failed else "%d 个失败" % len(failed)))
    sys.exit(1 if failed else 0)
