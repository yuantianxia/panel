#!/usr/bin/env python3
"""CNB 流水线发布脚本：Windows 制品 → Release。

参照 NSCJ-PD/OciMule-python/scripts/publish_release.py 的发布协议：
- 版本号由 desktop-vX.Y.Z 标签驱动（对应 commit 由 CNB_COMMIT 指定）
- 产物完全由流水线构建，不本地上传；附件仅安装包 + zip + zip.sha256 + desktop-update.json
- 创建/更新 Release、上传附件并全量下载校验 SHA256、清理多余附件、轮询等待注册完成
- make_latest=false，不抢占面板 latest 指针；回写 Windows 分支 release/desktop-update.json
"""
from __future__ import annotations

import hashlib
import json
import tempfile
import os
import re
import subprocess
import sys
import time
import urllib.error
import urllib.request
import zipfile

BASE = os.environ.get("CNB_API_ENDPOINT", "https://api.cnb.cool").rstrip("/")
WEB = "https://cnb.cool"
TAG_RE = re.compile(r"^desktop-v(\d+\.\d+\.\d+)$")


def api(method: str, path: str, body: dict | None = None, allow_404: bool = False):
    url = path if path.startswith("http") else BASE + path
    data = json.dumps(body).encode("utf-8") if body is not None else None
    headers = {
        "Authorization": "Bearer " + os.environ["CNB_TOKEN"],
        "Accept": "application/json",
        "User-Agent": "CluPanel-Desktop-Release",
    }
    if data is not None:
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=120) as resp:
            text = resp.read().decode("utf-8")
            return json.loads(text) if text.strip() else {}
    except urllib.error.HTTPError as exc:
        if allow_404 and exc.code == 404:
            return None
        raise RuntimeError(f"CNB API {method} {url} 失败（HTTP {exc.code}）：{exc.read().decode('utf-8', 'replace')[:300]}") from exc


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def sha256_file(path: str) -> str:
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def fetch_bytes(url: str) -> bytes:
    req = urllib.request.Request(url, headers={"User-Agent": "CluPanel-Desktop-Release"})
    try:
        with urllib.request.urlopen(req, timeout=600) as resp:
            return resp.read()
    except urllib.error.HTTPError:
        req.add_header("Authorization", "Bearer " + os.environ["CNB_TOKEN"])
        with urllib.request.urlopen(req, timeout=600) as resp:
            return resp.read()


def upload_asset(repo: str, release_id: str, path: str, download_url: str, existing: list) -> None:
    name = os.path.basename(path)
    size = os.path.getsize(path)
    local_sha = sha256_file(path)
    if any(a.get("name") == name for a in existing):
        for i in range(3):
            try:
                remote = fetch_bytes(download_url)
                if len(remote) == size and sha256_bytes(remote) == local_sha:
                    print(f"附件 {name} 已存在且哈希一致，跳过上传")
                    return
            except Exception as exc:
                print(f"校验既有附件 {name} 失败（{i + 1}/3）：{exc}")
            time.sleep(3)
        raise RuntimeError(f"附件 {name} 已存在但内容不一致；发布附件不可覆盖，请递增版本号并打新的 desktop-v* 标签")

    ticket = api("POST", f"/{repo}/-/releases/{release_id}/asset-upload-url",
                 {"asset_name": name, "size": size, "overwrite": False, "ttl": 0})
    put_url = ticket["upload_url"]
    if put_url.startswith("/"):
        put_url = BASE + put_url
    with open(path, "rb") as f:
        req = urllib.request.Request(put_url, data=f, method="PUT",
                                     headers={"Content-Type": "application/octet-stream"})
        with urllib.request.urlopen(req, timeout=1800) as resp:
            resp.read()
    verify_url = ticket["verify_url"]
    api("POST", verify_url, {})
    print(f"已上传附件：{name}（{size} bytes）")


def verify_asset(url: str, expected_sha: str, label: str) -> None:
    for i in range(5):
        try:
            if sha256_bytes(fetch_bytes(url)) == expected_sha:
                print(f"线上附件 SHA256 校验通过：{label}")
                return
        except Exception as exc:
            print(f"下载校验重试 {i + 1}（{exc}）")
        if i < 4:
            time.sleep(5)
    raise RuntimeError(f"线上附件下载校验失败：{url}")


def write_utf8_no_bom(path: str, content: str) -> None:
    os.makedirs(os.path.dirname(path) or ".", exist_ok=True)
    with open(path, "w", encoding="utf-8", newline="\n") as f:
        f.write(content)


def git(args: list[str], cwd: str, env: dict | None = None) -> str:
    out = subprocess.run(["git", *args], cwd=cwd, env=env, check=True, capture_output=True, text=True)
    return out.stdout.strip()


def write_update_manifest(repo: str, branch: str, commit: str, manifest_path: str) -> None:
    """用独立临时索引把更新清单原子回写到 Windows 分支最新提交（普通 push CAS，不强推）。"""
    token = os.environ["CNB_TOKEN"]
    remote = f"https://cnb.cool/{repo}.git"
    auth_env = os.environ.copy()
    auth_env.update({
        "GIT_TERMINAL_PROMPT": "0",
        "GIT_CONFIG_COUNT": "1",
        "GIT_CONFIG_KEY_0": "http.https://cnb.cool/.extraHeader",
        "GIT_CONFIG_VALUE_0": "Authorization: Basic " + __import__("base64").b64encode(f"cnb:{token}".encode()).decode(),
        "GIT_AUTHOR_NAME": "clupanel",
        "GIT_AUTHOR_EMAIL": "git@hanyuxin.cn",
        "GIT_COMMITTER_NAME": "clupanel",
        "GIT_COMMITTER_EMAIL": "git@hanyuxin.cn",
    })
    for attempt in range(1, 4):
        subprocess.run(["git", "fetch", "--no-tags", remote, f"refs/heads/{branch}"],
                       cwd=repo_root, env=auth_env, check=True, capture_output=True)
        base_sha = git(["rev-parse", "FETCH_HEAD"], repo_root, auth_env)
        tmp_index = os.path.join(temp_dir, f"index-{attempt}")
        tmp_msg = os.path.join(temp_dir, f"msg-{attempt}.txt")
        write_utf8_no_bom(tmp_msg, f"release(desktop): v{version} 更新清单（CNB Windows 构建）[ci skip]\n")
        idx_env = auth_env.copy()
        idx_env["GIT_INDEX_FILE"] = tmp_index
        try:
            git(["read-tree", base_sha], repo_root, idx_env)
            blob_sha = git(["hash-object", "-w", manifest_path], repo_root, idx_env)
            git(["update-index", "--add", "--cacheinfo", f"100644,{blob_sha},release/desktop-update.json"],
                repo_root, idx_env)
            tree_sha = git(["write-tree"], repo_root, idx_env)
            if tree_sha == git(["rev-parse", f"{base_sha}^{{tree}}"], repo_root, idx_env):
                print("Windows 分支清单已是最新，无需回写")
                return
            new_commit = git(["commit-tree", tree_sha, "-p", base_sha, "-F", tmp_msg], repo_root, idx_env)
            push = subprocess.run(["git", "push", remote, f"{new_commit}:refs/heads/{branch}"],
                                  cwd=repo_root, env=auth_env, capture_output=True, text=True)
            if push.returncode == 0:
                print(f"已回写更新清单到 {branch}（{new_commit}）")
                return
            print(f"清单回写第 {attempt} 次遇到并发更新，重试…")
            if attempt == 3:
                raise RuntimeError(f"清单回写 {branch} 连续 3 次被拒绝（未强推）：{push.stderr.strip()}")
            time.sleep(3)
        finally:
            for p in (tmp_index, tmp_msg):
                if os.path.exists(p):
                    os.remove(p)


def prepare_test_artifacts(version: str) -> None:
    """仅用于 api_trigger_desktop_release_test：构造模拟 Windows 构建产物验证发布链路。

    真实 desktop-release 的构建产物一律由 Windows Runner 上的 ci-desktop.ps1 产出，
    本函数不会被真实发布流水线调用。
    """
    bin_dir = os.path.join(repo_root, "bin", "desktop")
    publish_dir = os.path.join(bin_dir, "publish")
    os.makedirs(publish_dir, exist_ok=True)
    setup = os.path.join(bin_dir, f"CluPanel-Desktop-Setup-{version}.exe")
    zip_path = os.path.join(bin_dir, "CluPanel.Desktop-win-x64.zip")
    with open(os.path.join(publish_dir, "CluPanel.Desktop.exe"), "wb") as f:
        f.write(f"CI-ARTIFACT-TEST CluPanel Desktop {version}\n".encode())
    with zipfile.ZipFile(zip_path, "w", zipfile.ZIP_DEFLATED) as zf:
        zf.write(os.path.join(publish_dir, "CluPanel.Desktop.exe"), "CluPanel.Desktop.exe")
    with open(setup, "wb") as f:
        f.write(f"CI-ARTIFACT-TEST Inno Setup CluPanel Desktop {version}\n".encode())
    print(f"已构造测试产物：{setup}, {zip_path}")


def main() -> int:
    global repo_root, temp_dir, version
    global repo_root
    repo_root = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
    if len(sys.argv) < 2:
        print("usage: publish-desktop-release.py <tag> | --prepare-test-artifacts <version>")
        return 2
    if sys.argv[1] == "--prepare-test-artifacts":
        if not re.match(r"^\d+\.\d+\.\d+$", sys.argv[2] if len(sys.argv) > 2 else ""):
            print("非法测试版本号")
            return 2
        prepare_test_artifacts(sys.argv[2])
        return 0
    tag = sys.argv[1]
    m = TAG_RE.match(tag)
    if not m:
        print(f"skip: not desktop-vX.Y.Z tag ({tag})")
        return 0
    version = m.group(1)
    repo = os.environ.get("CNB_REPO_SLUG", "")
    if not (os.environ.get("CNB_TOKEN") and repo):
        print("missing CNB_TOKEN / CNB_REPO_SLUG")
        return 2

    temp_dir = tempfile.mkdtemp(prefix="clu-desktop-release-")
    os.makedirs(temp_dir, exist_ok=True)
    bin_dir = os.path.join(repo_root, "bin", "desktop")
    setup_name = f"CluPanel-Desktop-Setup-{version}.exe"
    setup_path = os.path.join(bin_dir, setup_name)
    zip_name = "CluPanel.Desktop-win-x64.zip"
    zip_path = os.path.join(bin_dir, zip_name)
    for p in (setup_path, zip_path):
        if not os.path.isfile(p):
            print(f"缺少构建产物 {p}")
            return 2

    download_base = f"{WEB}/{repo}/-/releases/download/{tag}"
    setup_sha = sha256_file(setup_path)
    zip_sha = sha256_file(zip_path)
    notes = f"CluPanel 桌面端 {version}（CNB Windows 构建，x64 自包含）"
    manifest = {
        "version": version,
        "notes": notes,
        "release_url": f"{WEB}/{repo}/-/releases/{tag}",
        "download_url": f"{download_base}/{setup_name}",
        "sha256": setup_sha,
        "zip_url": f"{download_base}/{zip_name}",
        "zip_sha256": zip_sha,
    }
    manifest_json = json.dumps(manifest, ensure_ascii=False, indent=2) + "\n"
    manifest_path = os.path.join(bin_dir, "desktop-update.json")
    write_utf8_no_bom(manifest_path, manifest_json)

    # 1. 版本单调性检查，禁止发布旧版本
    all_releases = []
    for page in range(1, 1000):
        rows = api("GET", f"/{repo}/-/releases?page={page}&page_size=100")
        if not rows:
            break
        all_releases.extend(rows)
    for r in all_releases:
        rt = r.get("tag_name", "")
        if TAG_RE.match(rt) and rt != tag and tuple(map(int, TAG_RE.match(rt).group(1).split("."))) > tuple(map(int, version.split("."))):
            raise RuntimeError(f"已存在更高版本桌面端 Release：{rt}，禁止发布旧版本 {version}")

    # 2. 标签必须仍指向当前构建提交
    commit = os.environ.get("CNB_COMMIT") or git(["rev-parse", "HEAD"], repo_root)
    if os.environ.get("CNB_EVENT", "").startswith("api_trigger"):
        print(f"api_trigger 测试构建：跳过远端标签提交校验（tag={tag}, commit={commit}）")
    else:
        tag_refs = subprocess.run(["git", "ls-remote", f"https://cnb.cool/{repo}.git",
                                   f"refs/tags/{tag}", f"refs/tags/{tag}^{{}}"],
                                  cwd=repo_root, capture_output=True, text=True, check=True).stdout.splitlines()
        tag_sha = peeled = None
        for line in tag_refs:
            parts = line.split()
            if len(parts) >= 2 and parts[1] == f"refs/tags/{tag}":
                tag_sha = parts[0].lower()
            elif len(parts) >= 2 and parts[1] == f"refs/tags/{tag}^{{}}":
                peeled = parts[0].lower()
        remote_tag_commit = peeled or tag_sha
        if remote_tag_commit != commit.lower():
            raise RuntimeError(f"远端标签 {tag} 指向 {remote_tag_commit}，与构建提交 {commit} 不一致，拒绝发布")

    # 3. 创建或获取 Release（make_latest=false，不抢占面板 latest 指针）
    rel = api("GET", f"/{repo}/-/releases/tags/{tag}", allow_404=True)
    if not rel:
        rel = api("POST", f"/{repo}/-/releases",
                  {"tag_name": tag, "target_commitish": commit, "name": f"CluPanel Desktop {version}",
                   "body": notes, "draft": False, "prerelease": False, "make_latest": "false"})
    if rel.get("draft") or rel.get("prerelease"):
        raise RuntimeError(f"Release {tag} 处于 draft 或 prerelease 状态，拒绝写入正式附件")
    release_id = str(rel["id"])

    # 4. 上传附件并逐一全量下载校验 SHA256
    detail = api("GET", f"/{repo}/-/releases/tags/{tag}")
    existing = detail.get("assets") or []
    upload_asset(repo, release_id, setup_path, f"{download_base}/{setup_name}", existing)
    upload_asset(repo, release_id, zip_path, f"{download_base}/{zip_name}", existing)
    verify_asset(f"{download_base}/{setup_name}", setup_sha, setup_name)
    verify_asset(f"{download_base}/{zip_name}", zip_sha, zip_name)

    # zip.sha256 校验码（sha256sum 兼容格式，对齐 OciMule-python）
    sum_path = os.path.join(bin_dir, f"{zip_name}.sha256")
    write_utf8_no_bom(sum_path, f"{zip_sha}  {zip_name}\n")
    upload_asset(repo, release_id, sum_path, f"{download_base}/{zip_name}.sha256", existing)
    verify_asset(f"{download_base}/{zip_name}.sha256", sha256_file(sum_path), f"{zip_name}.sha256")

    upload_asset(repo, release_id, manifest_path, f"{download_base}/desktop-update.json", existing)
    verify_asset(f"{download_base}/desktop-update.json", sha256_file(manifest_path), "desktop-update.json")

    # 5. 清理非目标附件，只保留四个交付件，并轮询等待附件注册最终一致
    keep = {setup_name, zip_name, f"{zip_name}.sha256", "desktop-update.json"}
    final = None
    for attempt in range(12):
        final = api("GET", f"/{repo}/-/releases/tags/{tag}")
        names = [a.get("name") for a in (final.get("assets") or [])]
        for a in final.get("assets") or []:
            if a.get("name") not in keep:
                api("DELETE", f"/{repo}/-/releases/{release_id}/assets/{a['id']}")
                print(f"removed extra asset: {a.get('name')}")
        names = [a.get("name") for a in (api("GET", f"/{repo}/-/releases/tags/{tag}").get("assets") or [])]
        if keep <= set(names) and set(names) <= keep:
            break
        print(f"assets not fully registered yet (attempt {attempt + 1}/12): {names}")
        time.sleep(5)
    names = [a.get("name") for a in final.get("assets") or []]
    ok = keep <= set(names) and not (set(names) - keep)
    print("PUBLISH OK" if ok else f"PUBLISH CHECK FAILED: {names}")
    if not ok:
        return 1

    # 6. 正式发版才回写 Windows 分支更新清单；api_trigger 仅验证 Release 上传链路
    if os.environ.get("CNB_EVENT", "").startswith("api_trigger"):
        print("api_trigger 测试构建：跳过 Windows 分支更新清单回写")
    else:
        write_update_manifest(repo, "Windows", commit, manifest_path)
    print(f"发布完成：{tag}")
    print(f"安装包下载地址：{download_base}/{setup_name}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
