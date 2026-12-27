// Shared main/tag quality gate. The frontend is rebuilt in a temporary workspace:
// the checked-in Go-embedded web/dist is compared against that clean rebuild and
// replaced by it on mismatch, so release binaries always embed current sources.
import { execFileSync } from 'node:child_process';
import { cp, mkdtemp, readdir, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { brotliDecompressSync, gunzipSync } from 'node:zlib';
import { command, hashFile } from './panel-release.mjs';

export async function treeHashes(root, relative = '') {
  const result = {};
  for (const entry of (await readdir(join(root, relative), { withFileTypes: true })).sort((a, b) => a.name.localeCompare(b.name))) {
    const name = relative ? `${relative}/${entry.name}` : entry.name;
    if (entry.isDirectory()) Object.assign(result, await treeHashes(root, name));
    else if (entry.isFile()) result[name] = await hashFile(join(root, name));
    else throw new Error(`unsupported embedded artifact: ${name}`);
  }
  return result;
}
export async function compareDist(embedded, rebuilt) {
  const expected = await treeHashes(embedded), actual = await treeHashes(rebuilt);
  const names = [...new Set([...Object.keys(expected), ...Object.keys(actual)])].sort();
  if (!names.length || !expected['index.html'] || !actual['index.html']) throw new Error('embedded or rebuilt frontend is empty/missing index.html');
  const changed = names.filter(name => expected[name] !== actual[name]);
  if (!changed.length) {
    console.log(`frontend consistency: ${names.length} files match (SHA256)`);
    return false;
  }
  console.error(`embedded frontend differs from clean build (${changed.length}/${names.length} files):\n  ${changed.join('\n  ')}`);
  return true;
}
// P0-1：.gitattributes 曾对 web/** 强制换行转换，预压缩流与字体按文本入库
// 产生坏字节（2026-12-15 审查复现：17 份压缩件解压失败、42 份字体长度异常，
// 均可通过提交字节 CRLF→LF 精确复现）。压缩协商修复后二进制属性已入库，
// 以下检查在干净重建覆盖 dist 之前（Git 提交对象）与之后（最终嵌入目录）
// 独立运行：解码失败、压缩内容与原文不符或字体长度不符直接拒绝发布；
// 构建哈希差异仍由 compareDist 单独报告，保留干净重建机制。
const ASSET_SUFFIX = /\.(br|gz|woff2?)$/;

async function listDistFiles(root, relative = '') {
  const out = [];
  for (const entry of await readdir(join(root, relative), { withFileTypes: true })) {
    const name = relative ? `${relative}/${entry.name}` : entry.name;
    if (entry.isDirectory()) out.push(...await listDistFiles(root, name));
    else if (entry.isFile()) out.push(name);
    else throw new Error(`unsupported embedded artifact: ${name}`);
  }
  return out;
}

// 校验内核：names 中全部压缩件/字体按字节校验，任一异常抛错。
// read(name) → Promise<Buffer>；同步读函数同样兼容（await 透传）。
export async function assertAssetsValid(names, read) {
  const assets = names.filter(name => ASSET_SUFFIX.test(name));
  if (!assets.length) throw new Error('no compressed/font assets found in web/dist');
  const bad = [];
  for (const name of assets) {
    try {
      const bytes = await read(name);
      const ext = name.slice(name.lastIndexOf('.') + 1);
      if (ext === 'gz' || ext === 'br') {
        const plain = ext === 'gz' ? gunzipSync(bytes) : brotliDecompressSync(bytes);
        if (!plain.equals(await read(name.slice(0, -3)))) throw new Error('compressed content mismatch');
      } else if (bytes.length <= 12 || bytes.readUInt32BE(8) !== bytes.length) {
        throw new Error('font length mismatch');
      }
    } catch (error) {
      bad.push(`${name}: ${error.message}`);
    }
  }
  if (bad.length) throw new Error(`web/dist assets corrupted (${bad.length}/${assets.length}):\n  ${bad.join('\n  ')}`);
  return assets.length;
}

// Git 提交对象校验：直接从 HEAD 读原始字节（工作区换行转换会掩盖问题）。
export function verifyCommittedDist(root) {
  const git = (...args) => execFileSync('git', args, { cwd: root, maxBuffer: 64 * 1024 * 1024 });
  const names = git('ls-tree', '-r', '-z', '--name-only', 'HEAD', 'web/dist').toString().split('\0').filter(Boolean);
  if (!names.includes('web/dist/index.html')) throw new Error('web/dist missing from HEAD');
  return assertAssetsValid(names, name => git('cat-file', 'blob', `HEAD:${name}`));
}

// 最终嵌入目录校验：干净重建（或替换后）落盘的 dist 在 go build 前再验一次。
// 路径与 frontendGate 对齐（root → web/dist；frontendGate 的 source=join(root,'web')）。
export async function verifyDistDir(root) {
  const dist = join(root, 'web', 'dist');
  const names = await listDistFiles(dist);
  if (!names.includes('index.html')) throw new Error('embedded frontend is empty/missing index.html');
  return assertAssetsValid(names, name => readFile(join(dist, name)));
}

export async function frontendGate(root, run = command) {
  const temporary = await mkdtemp(join(tmpdir(), 'panel-frontend-gate-'));
  try {
    const source = join(root, 'web'), work = join(temporary, 'web');
    await cp(source, work, { recursive: true, filter: path => !['node_modules', 'dist'].some(name => path === join(source, name)) });
    const options = { cwd: work, env: { CI: 'true' }, inherit: true };
    await run('npm', ['ci', '--no-audit', '--no-fund'], options);
    const pkg = JSON.parse(await readFile(join(work, 'package.json'), 'utf8'));
    // REL-05：typecheck/lint/test 为必需脚本——缺失时报错而非静默跳过必需检查
    for (const script of ['typecheck', 'lint', 'test']) {
      if (pkg.scripts?.[script]) await run('npm', ['run', script], options);
      else throw new Error(`frontend ${script}: not defined in package.json (required gate)`);
    }
    // Intentionally mandatory, NOT --if-present, even when typecheck/tests exist.
    await run('npm', ['run', 'build'], options);
    // Release binaries embed web/dist at go build time, later in this same CI
    // workspace, so on committed/rebuilt mismatch adopt the clean rebuild and
    // keep going: shipped assets then always match current sources, and stale
    // embedding becomes structurally impossible. The diff above keeps the
    // mismatch visible (2026-12-03: byte-identical inputs still produced
    // different SFC chunks on CI; root cause never isolated, gated 4 builds).
    if (await compareDist(join(source, 'dist'), join(work, 'dist'))) {
      console.warn(`frontend gate: replacing web/dist with the clean rebuild (${process.platform}/${process.arch}, node ${process.version})`);
      await rm(join(source, 'dist'), { recursive: true, force: true });
      await cp(join(work, 'dist'), join(source, 'dist'), { recursive: true });
    }
  } finally { await rm(temporary, { recursive: true, force: true }); }
}
async function main() {
  const mode = process.argv[2] || 'all';
  // go / frontend 为拆分模式：供流水线把两侧门禁放到并行 Pipeline 各自独立执行；
  // all 保持原顺序（node 测试 → go vet/test → 前端干净重建替换 dist → go build 嵌入最终 dist）。
  if (!['all', 'go', 'frontend'].includes(mode)) throw new Error('usage: node scripts/ci-gate.mjs [all|go|frontend]');
  const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
  const goTests = async () => {
    // REL-05：补齐此前静默缺失的检查——桌面端嵌入资产冒烟测试（app.test.cjs）
    await command(process.execPath, ['--test', 'scripts/panel-release.test.mjs', 'scripts/safety.test.mjs', 'scripts/loopback-repair.test.mjs'], { cwd: root, inherit: true });
    await command(process.execPath, ['--test', 'internal/desktop/ui/app.test.cjs'], { cwd: root, inherit: true });
    await command('go', ['vet', './...'], { cwd: root, inherit: true });
    await command('go', ['test', './...'], { cwd: root, inherit: true });
  };
  const goBuild = () => command('go', ['build', './...'], { cwd: root, env: { CGO_ENABLED: '0' }, inherit: true });
  // P0-1：先验提交对象——坏字节在覆盖 dist 之前就拒绝发布。
  await verifyCommittedDist(root);
  if (mode === 'frontend') {
    await frontendGate(root);
    // P0-1：干净重建（或替换后）的最终嵌入目录在 go build 前再验一次。
    await verifyDistDir(root);
  } else {
    await goTests();
    if (mode === 'all') {
      await frontendGate(root);
      await verifyDistDir(root);
    }
    await goBuild();
  }
}
if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main().catch(error => { console.error(error.message); process.exitCode = 1; });
}
