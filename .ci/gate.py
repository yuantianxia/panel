#!/usr/bin/env python3
"""jiaoben 分支（脚本仓库）门禁。

只做确定性检查，不联网：
1. scripts/*.sh 不得出现 `{{`（旧占位符规范残留；引擎不替换 script，出现即恒缺参）
2. 每个脚本 bash -n 语法通过
3. catalog.json 的 script_sha256 与脚本实际字节一致
   （清单不变时面板会复用旧快照字节，靠它触发强制重下才能让修复落地）
4. 清单 params 与脚本内 PANEL_PARAM_* 一一对应；script 为 jiaoben raw 直链

docs/ 需要讲 compose/native 的 {{参数}} 语义，故 `{{` 扫描范围只限 scripts/*.sh。
"""
import hashlib
import json
import os
import re
import subprocess
import sys

ROOT = os.environ.get("CNB_BUILD_WORKSPACE") or os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SCRIPTS = os.path.join(ROOT, "scripts")
CATALOG = os.path.join(ROOT, "catalog.json")

problems = []


def fail(msg):
    problems.append(msg)


def load_catalog():
    try:
        with open(CATALOG, encoding="utf-8") as f:
            data = json.load(f)
    except Exception as exc:  # noqa: BLE001
        print("catalog.json 解析失败: %s" % exc)
        sys.exit(1)
    return data["apps"] if isinstance(data, dict) else data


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


def check_syntax(names):
    for name in names:
        proc = subprocess.run(["bash", "-n", os.path.join(SCRIPTS, name)], capture_output=True, text=True)
        if proc.returncode != 0:
            fail("scripts/%s 语法检查失败: %s" % (name, proc.stderr.strip()))


def check_apps(apps, names):
    seen = set()
    for app in apps:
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
    keys = {a.get("key") for a in apps}
    for name in names:
        if name[:-3] not in keys:
            fail("scripts/%s 未在 catalog.json 登记" % name)


def main():
    apps = load_catalog()
    names = check_placeholders()
    check_syntax(names)
    check_apps(apps, names)
    if problems:
        print("jiaoben 门禁未通过（%d 项）：" % len(problems))
        for msg in problems:
            print("  - " + msg)
        sys.exit(1)
    print("jiaoben 门禁通过：%d 个脚本，无 {{ 残留，script_sha256 与内容一致" % len(names))


if __name__ == "__main__":
    main()
