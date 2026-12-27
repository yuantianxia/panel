#!/usr/bin/env python3
"""jiaoben 门禁（.ci/gate.py）三态/边缘场景烟测，离线、无第三方依赖。

gate.py 靠 __file__ 定位自己的检出，所以每个用例都把 gate.py 拷进
tempfile.mkdtemp() 的假检出里再跑，绝不在真仓库里动文件。

用例统一断言两件事：退出码 rc，以及关键输出子串（含报错文案里的实算摘要）。

用法：python3 .ci/stub_smoke.py        （不要挂进 .cnb.yml）
"""
import hashlib
import json
import os
import shutil
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
GATE_SRC = os.path.join(HERE, "gate.py")
RAW_FMT = "https://cnb.cool/hanyuxin/panel/-/git/raw/jiaoben/scripts/%s.sh"

FAKE_LIB = "# fake common lib\npm_fake() { :; }\n"
COMMON_BEGIN = "# BEGIN COMMON LIB (managed by tools/render; do not edit)"
COMMON_END = "# END COMMON LIB"


def with_lib(body):
    lines = body.split("\n")
    if lines and lines[0].startswith("#!"):
        lines = lines[1:]
    return "#!/bin/bash\n%s\n%s\n%s\n%s\n" % (COMMON_BEGIN, FAKE_LIB.strip(), COMMON_END, "\n".join(lines).strip("\n"))


OK_SH = with_lib('# 正常脚本\nprintf \'%s\\n\' "$PANEL_PARAM_FOO"\n')

passed = 0
failed = []


def sha(content):
    return hashlib.sha256(content.encode("utf-8")).hexdigest()


def app_entry(key, content, params=("foo",), digest=None):
    return {
        "key": key,
        "name": key,
        "kind": "script",
        "script": RAW_FMT % key,
        "script_sha256": sha(content) if digest is None else digest,
        "params": [{"key": p, "def": ""} for p in params],
    }


def make_tree(tmp, scripts, catalog, omit_lib=False):
    """在 tmp 下造假检出：scripts/*.sh（dict）+ lib/common.sh + catalog.json（None=不写 / str=原样写 / dict=list=json 写）。"""
    root = os.path.join(tmp, "repo")
    sdir = os.path.join(root, "scripts")
    os.makedirs(sdir)
    os.makedirs(os.path.join(root, ".ci"))
    if not omit_lib:
        os.makedirs(os.path.join(root, "lib"))
        with open(os.path.join(root, "lib", "common.sh"), "w", encoding="utf-8") as f:
            f.write(FAKE_LIB)
    shutil.copy(GATE_SRC, os.path.join(root, ".ci", "gate.py"))
    for name, content in scripts.items():
        # 清单对 LF 字节计算摘要，Windows 写入测试脚本时也必须保持一致。
        with open(os.path.join(sdir, name), "w", encoding="utf-8", newline="\n") as f:
            f.write(content)
    if catalog is not None:
        with open(os.path.join(root, "catalog.json"), "w", encoding="utf-8") as f:
            if isinstance(catalog, str):
                f.write(catalog)
            else:
                json.dump(catalog, f, ensure_ascii=False)
    return root


def run(root, mode=None):
    env = dict(os.environ)
    env.pop("GATE_MODE", None)
    env.pop("CNB_BUILD_WORKSPACE", None)
    if mode is not None:
        env["GATE_MODE"] = mode
    proc = subprocess.run([sys.executable, os.path.join(root, ".ci", "gate.py")],
                          capture_output=True, text=True, env=env, cwd=root)
    return proc.returncode, (proc.stdout or "") + (proc.stderr or "")


def case(name, scripts, catalog, mode, expect_rc, must_contain=(), must_not=(), omit_lib=False):
    """expect_rc: 0 / 非0（写 None）/ 具体码。must_contain 逐条断言出现在输出里。"""
    global passed
    tmp = tempfile.mkdtemp(prefix="stub-smoke-")
    try:
        root = make_tree(tmp, scripts, catalog, omit_lib=omit_lib)
        rc, out = run(root, mode)
        errs = []
        if expect_rc == "nonzero":
            if rc == 0:
                errs.append("期望 rc≠0，实际 rc=0")
        elif rc != expect_rc:
            errs.append("期望 rc=%s，实际 rc=%s" % (expect_rc, rc))
        for frag in must_contain:
            if frag not in out:
                errs.append("输出缺少片段: %r" % frag)
        for frag in must_not:
            if frag in out:
                errs.append("输出不应包含片段: %r" % frag)
        if errs:
            failed.append((name, errs, out))
            print("FAIL %s" % name)
            for e in errs:
                print("     - " + e)
        else:
            passed += 1
            print("ok   %s" % name)
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


def main():
    good = {"demo.sh": OK_SH}
    good_cat = {"apps": [app_entry("demo", OK_SH)]}

    # --- 基线：正常树 strict / pr 都通过 ---
    case("基线 strict 全绿", good, good_cat, "strict", 0, ["jiaoben 门禁通过（strict 模式：1 个脚本"])
    case("基线 pr 全绿", good, good_cat, "pr", 0, ["jiaoben 门禁通过（pr 模式：1 个脚本"])

    # --- 无 catalog：解析失败 rc≠0，且脚本层问题一起报出（不能早退盖掉）---
    case("无 catalog + scripts/ 报错同时报出",
         {"demo.sh": OK_SH, "bad.sh": with_lib("echo {{OOPS}}\n")},
         None, "strict", "nonzero",
         ["catalog.json 解析失败", "出现 {{"])

    # --- 坏 catalog：非法 JSON / 顶层非对象 / 缺 apps ---
    case("坏 catalog：非法 JSON", good, "{not json at all", "strict", "nonzero",
         ["catalog.json 解析失败"])
    case("坏 catalog：顶层是数组", good, [1, 2, 3], "strict", "nonzero",
         ["catalog.json 解析失败", "顶层应为对象"])
    case("坏 catalog：缺 apps", good, {"app": []}, "strict", "nonzero",
         ["catalog.json 解析失败", "缺少 apps 键"])
    case("坏 catalog：apps 非数组", good, {"apps": {"demo": 1}}, "strict", "nonzero",
         ["catalog.json 解析失败", "apps 应为数组"])

    # --- 空 scripts/ ---
    case("空 scripts/", {}, {"apps": []}, "strict", "nonzero", ["scripts/ 下没有 .sh 文件"])

    # --- strict vs pr：多一个未登记脚本 ---
    two = {"demo.sh": OK_SH, "extra.sh": with_lib("echo hi\n")}
    case("未登记脚本：pr 只提示 rc=0", two, good_cat, "pr", 0,
         ["scripts/extra.sh 未登记，push 阶段必查"], must_not=["门禁未通过"])
    case("未登记脚本：strict 红", two, good_cat, "strict", "nonzero",
         ["scripts/extra.sh 未在 catalog.json 登记"])

    # --- {{ 残留 ---
    brace = with_lib("echo {{FOO}}\n")
    case("{{ 残留 strict 红", {"demo.sh": brace},
         {"apps": [app_entry("demo", brace)]}, "strict", "nonzero", ["出现 {{"])
    case("{{ 残留 pr 也红", {"demo.sh": brace},
         {"apps": [app_entry("demo", brace)]}, "pr", "nonzero", ["出现 {{"])

    # --- script_sha256 不符：要报出应为的正确值 ---
    case("script_sha256 不符", good,
         {"apps": [app_entry("demo", OK_SH, digest="0" * 64)]}, "strict", "nonzero",
         ["script_sha256 与 scripts/demo.sh 不一致", sha(OK_SH)])

    # --- bash -n 语法失败 ---
    bad_sh = with_lib("if true; then\n  echo oops\n")
    case("bash -n 语法失败", {"demo.sh": bad_sh},
         {"apps": [app_entry("demo", bad_sh)]}, "pr", "nonzero", ["语法检查失败"])

    # --- params 与 PANEL_PARAM_* 双向差集 ---
    case("清单声明了参数但脚本未读", good,
         {"apps": [app_entry("demo", OK_SH, params=("foo", "bar"))]}, "strict", "nonzero",
         ["声明了参数 bar 但脚本未读取 PANEL_PARAM_BAR"])
    case("脚本读了参数但清单未声明", good,
         {"apps": [app_entry("demo", OK_SH, params=())]}, "strict", "nonzero",
         ["脚本读取 PANEL_PARAM_FOO 但清单未声明参数 foo"])

    # --- 其它登记关系 ---
    case("script 不是 raw 直链", good,
         {"apps": [dict(app_entry("demo", OK_SH), script="https://example.com/demo.sh")]},
         "strict", "nonzero", ["script 应为 raw 直链"])
    case("清单 entries 缺脚本文件", good,
         {"apps": [app_entry("ghost", OK_SH)]}, "strict", "nonzero",
         ["应用 ghost 缺少 scripts/ghost.sh"])

    # --- 公共库内嵌块一致性 ---
    plain = "#!/bin/bash\nprintf '%s\\n' \"$PANEL_PARAM_FOO\"\n"
    case("缺少公共库内嵌块", {"demo.sh": plain}, {"apps": [app_entry("demo", plain)]},
         "strict", "nonzero", ["公共库内嵌块缺失"])
    wrong_lib = "#!/bin/bash\n" + COMMON_BEGIN + "\n# stale lib\n" + COMMON_END + "\n"
    case("公共库内嵌块过期", {"demo.sh": wrong_lib}, {"apps": [app_entry("demo", wrong_lib)]},
         "pr", "nonzero", ["内嵌公共库与 lib/common.sh 不一致"])
    case("lib/common.sh 缺失", good, good_cat, "strict", "nonzero",
         ["缺少 lib/common.sh"], omit_lib=True)

    total = passed + len(failed)
    print("stub_smoke: %d 用例，%s" % (total, "全部通过" if not failed else "%d 个失败" % len(failed)))
    if failed:
        for name, errs, out in failed:
            print("--- %s 输出 ---" % name)
            print(out.rstrip())
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
