#!/usr/bin/env python3
"""jiaoben 分支（脚本仓库）门禁，支持 strict / pr 两种强度。

只做确定性检查，不联网：
1. scripts/*.sh 不得出现 `{{`（旧占位符规范残留；引擎不替换 script，出现即恒缺参）  —— strict/pr 都查
2. 每个脚本 bash -n 语法通过                                                    —— strict/pr 都查
3. catalog.json 的 script_sha256 与脚本实际字节一致
   （清单不变时面板会复用旧快照字节，靠它触发强制重下才能让修复落地）              —— strict/pr 都查
4. 已登记条目：清单 params 与脚本内 PANEL_PARAM_* 一一对应、script 为 jiaoben raw 直链 —— strict/pr 都查
5. scripts/ 下未在 catalog.json 登记的脚本：pr 阶段只提示，push（strict）阶段 fail
6. 每个 scripts/*.sh 内嵌公共库块与 lib/common.sh 完全一致（由 tools/render.mjs 同步） —— strict/pr 都查

模式由环境变量 GATE_MODE 决定（.cnb.yml 显式传参，不猜平台环境变量）：
  push（默认 strict）→ 6 项全查，未登记即红
  pull_request       → GATE_MODE=pr，未登记只提示，其余一律照查

docs/ 需要讲 compose/native 的 {{参数}} 语义，故 `{{` 扫描范围只限 scripts/*.sh。
检查对象是「本文件所在检出」，不是 $CNB_BUILD_WORKSPACE —— 见 locate_root()。
"""
import hashlib
import json
import os
import re
import subprocess
import sys

MODE = (os.environ.get("GATE_MODE") or "strict").strip().lower() or "strict"

def repo_root(path):
    """path 像不像 jiaoben 检出（同时有 scripts/ 与 catalog.json）—— 只用于 env 兜底的猜测。"""
    return bool(path) and os.path.isdir(os.path.join(path, "scripts")) \
        and os.path.isfile(os.path.join(path, "catalog.json"))


def locate_root():
    """门禁根目录：脚本自身所在 checkout 优先，CNB_BUILD_WORKSPACE 只兜底。

    开发容器 / 本机 shell 里 CNB_BUILD_WORKSPACE 常常有值（指向主工作区），
    让它优先就会在副本目录里查到另一棵树 —— 坏副本也能报「通过」，是假绿灯。

    两侧判定不同：here 只要有 scripts/ 就认（这是自己的检出，catalog.json 被误删 /
    拷贝不全时交给 load_catalog() 报解析失败，不能落到 env 去查另一棵树）；env 是猜测，
    才要求同时有 scripts/ 与 catalog.json。
    """
    here = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    if os.path.isdir(os.path.join(here, "scripts")):
        return here
    env = os.environ.get("CNB_BUILD_WORKSPACE") or ""
    if repo_root(env):
        return env
    print("找不到门禁根目录：%s 与 %s 都不是 jiaoben 检出（需有 scripts/，env 兜底还需 catalog.json）"
          % (here, env or "CNB_BUILD_WORKSPACE 未设置"))
    sys.exit(1)


ROOT = locate_root()
SCRIPTS = os.path.join(ROOT, "scripts")
CATALOG = os.path.join(ROOT, "catalog.json")
COMMON_LIB = os.path.join(ROOT, "lib", "common.sh")
COMMON_BEGIN = "# BEGIN COMMON LIB"
COMMON_END = "# END COMMON LIB"

problems = []


def fail(msg):
    problems.append(msg)


def load_catalog():
    """读 catalog.json。任何解析/结构问题都记成门禁问题后返回 None（不在此 exit）。

    早退会把脚本层的报错全盖掉：比如 scripts/ 空目录 + catalog.json 坏掉时，
    只报 catalog 解析失败、看不到「scripts/ 下没有 .sh 文件」。现在两类一起报。
    """
    try:
        with open(CATALOG, encoding="utf-8") as f:
            data = json.load(f)
    except OSError as exc:
        fail("catalog.json 解析失败：读不到文件（%s）" % exc)
        return None
    except Exception as exc:  # noqa: BLE001
        fail("catalog.json 解析失败: %s" % exc)
        return None
    if not isinstance(data, dict):
        fail('catalog.json 解析失败：顶层应为对象 {"apps": [...]}（当前: %s）' % type(data).__name__)
        return None
    if "apps" not in data:
        fail('catalog.json 解析失败：缺少 apps 键（顶层应为 {"apps": [...]}）')
        return None
    apps = data["apps"]
    if not isinstance(apps, list):
        fail("catalog.json 解析失败：apps 应为数组（当前: %s）" % type(apps).__name__)
        return None
    return apps


def check_placeholders():
    names = sorted(n for n in os.listdir(SCRIPTS) if n.endswith(".sh"))
    if not names:
        fail("scripts/ 下没有 .sh 文件")
    for name in names:
        with open(os.path.join(SCRIPTS, name), encoding="utf-8", errors="replace") as f:
            for no, line in enumerate(f, 1):
                if "{{" in line:
                    fail("scripts/%s:%d 出现 {{（旧占位符规范残留，改用 PANEL_PARAM_*）：%s"
                         % (name, no, line.strip()[:120]))
    return names


def check_common_lib(names):
    if not os.path.isfile(COMMON_LIB):
        fail("缺少 lib/common.sh（公共库源文件，scripts/*.sh 的内嵌块由它同步）")
        return
    with open(COMMON_LIB, encoding="utf-8") as f:
        expected = f.read().replace("\r\n", "\n").strip()
    for name in names:
        with open(os.path.join(SCRIPTS, name), encoding="utf-8", errors="replace") as f:
            text = f.read().replace("\r\n", "\n")
        begins = [i for i, line in enumerate(text.split("\n")) if line.startswith(COMMON_BEGIN)]
        ends = [i for i, line in enumerate(text.split("\n")) if line.startswith(COMMON_END)]
        if len(begins) != 1 or len(ends) != 1 or begins[0] >= ends[0]:
            fail("scripts/%s 公共库内嵌块缺失或数量异常（应各 1 处 %s / %s），请运行 node tools/render.mjs"
                 % (name, COMMON_BEGIN, COMMON_END))
            continue
        lines = text.split("\n")
        inner = "\n".join(lines[begins[0] + 1:ends[0]]).strip()
        if inner != expected:
            fail("scripts/%s 内嵌公共库与 lib/common.sh 不一致，请运行 node tools/render.mjs 后提交" % name)


def check_syntax(names):
    for name in names:
        proc = subprocess.run(["bash", "-n", os.path.join(SCRIPTS, name)], capture_output=True, text=True)
        if proc.returncode != 0:
            fail("scripts/%s 语法检查失败: %s" % (name, proc.stderr.strip()))


def check_apps(apps, names):
    """只查 catalog.json 已登记的条目；返回未登记的脚本文件名。"""
    seen = set()
    for app in apps:
        if not isinstance(app, dict):
            fail("catalog.json 里的应用条目应为对象（当前: %s）" % type(app).__name__)
            continue
        if app.get("kind") != "script":
            continue
        key = app.get("key", "?")
        if key in seen:
            fail("应用 key 重复: %s" % key)
        seen.add(key)
        path = os.path.join(SCRIPTS, key + ".sh")
        if not os.path.isfile(path):
            fail("应用 %s 缺少 scripts/%s.sh" % (key, key))
            continue
        url = app.get("script", "")
        expect = "https://cnb.cool/hanyuxin/panel/-/git/raw/jiaoben/scripts/%s.sh" % key
        if url != expect:
            fail("应用 %s 的 script 应为 raw 直链 %s（当前: %s）" % (key, expect, url))
        with open(path, "rb") as f:
            content = f.read()
        digest = hashlib.sha256(content).hexdigest()
        declared = app.get("script_sha256", "")
        if not declared:
            fail("应用 %s 未声明 script_sha256（清单不变时面板复用旧快照字节，脚本修复不会落地）" % key)
        elif declared != digest:
            fail("应用 %s 的 script_sha256 与 scripts/%s.sh 不一致，应为 %s" % (key, key, digest))
        text = content.decode("utf-8", errors="replace")
        params = [p.get("key") for p in app.get("params", [])]
        if len(params) != len(set(params)):
            fail("应用 %s 参数 key 重复" % key)
        refs = set(re.findall(r"PANEL_PARAM_([A-Z0-9_]+)", text))
        declared_up = {p.upper() for p in params}
        for missing in sorted(declared_up - refs):
            fail("应用 %s 声明了参数 %s 但脚本未读取 PANEL_PARAM_%s" % (key, missing.lower(), missing))
        for extra in sorted(refs - declared_up):
            fail("应用 %s 脚本读取 PANEL_PARAM_%s 但清单未声明参数 %s" % (key, extra, extra.lower()))
    return [n for n in names if n[:-3] not in seen]


def main():
    if MODE not in ("strict", "pr"):
        print("GATE_MODE 只支持 strict / pr（当前: %s）" % MODE)
        sys.exit(1)
    apps = load_catalog()
    names = check_placeholders()
    check_common_lib(names)
    check_syntax(names)
    pending = []
    if apps is None:
        # catalog 读不出来就没法核对登记关系：只跳过这两类检查，脚本层照查照报。
        print("catalog.json 不可用，跳过「已登记条目」「登记完整」检查")
    else:
        pending = check_apps(apps, names)
        if MODE == "pr":
            for name in pending:
                print("[pr] scripts/%s 未登记，push 阶段必查" % name)
        else:
            for name in pending:
                fail("scripts/%s 未在 catalog.json 登记" % name)
    registered = len(names) - len(pending)
    if problems:
        print("jiaoben 门禁未通过（%s 模式，%d 项）：" % (MODE, len(problems)))
        for msg in problems:
            print("  - " + msg)
        sys.exit(1)
    if MODE == "pr":
        print("jiaoben 门禁通过（pr 模式：%d 个脚本，%d 已登记 / %d 待登记）"
              % (len(names), registered, len(pending)))
    else:
        print("jiaoben 门禁通过（strict 模式：%d 个脚本，无 {{ 残留，script_sha256 与内容一致）" % len(names))


if __name__ == "__main__":
    main()
