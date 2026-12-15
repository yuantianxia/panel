// P0-1：web/dist 压缩件/字体字节校验内核的单元测试——拒收类别覆盖
// 解码失败、压缩内容与原文不符、字体长度不符、空表拒收；非资产文件忽略。
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { brotliCompressSync, brotliDecompressSync, gzipSync } from 'node:zlib';
import { assertAssetsValid } from './ci-gate.mjs';

const PLAIN = Buffer.from('const app = "payload";\n');

test('assertAssetsValid 接收全部健康资产并返回数量', async () => {
  const files = {
    'assets/index.css': Buffer.from('#app{}\n'),
    'assets/index.js': PLAIN,
    'assets/index.js.br': brotliCompressSync(PLAIN),
    'assets/index.js.gz': gzipSync(PLAIN),
    'assets/font.woff2': woff2(),
  };
  const count = await assertAssetsValid(Object.keys(files), name => files[name]);
  assert.equal(count, 3); // 仅压缩件/字体计数，css 不计入
});

test('assertAssetsValid 拒收解压失败的 gzip/br', async () => {
  const files = {
    'assets/a.js.gz': Buffer.from('not-a-gzip-stream'),
    'assets/b.js.br': Buffer.from('not-a-brotli-stream'),
  };
  await assert.rejects(() => assertAssetsValid(Object.keys(files), name => files[name]), /corrupted \(2\/2\)/);
});

test('assertAssetsValid 拒收压缩内容与原文不符', async () => {
  const files = {
    'assets/a.js.br': brotliCompressSync(PLAIN),
    'assets/a.js': Buffer.from('different plain content\n'),
  };
  await assert.rejects(() => assertAssetsValid(Object.keys(files), name => files[name]), /content mismatch/);
});

test('assertAssetsValid 拒收原文缺失的压缩件（读失败）', async () => {
  const files = { 'assets/a.js.br': brotliCompressSync(PLAIN) }; // a.js 不存在
  await assert.rejects(() => assertAssetsValid(Object.keys(files), name => files[name] ?? Promise.reject(new Error('ENOENT'))), /ENOENT/);
});

test('assertAssetsValid 拒收字体长度不符与头部过短', async () => {
  const bad = woff2();
  bad.writeUInt32BE(bad.length + 5, 8);
  const files = {
    'assets/bad.woff2': bad,
    'assets/short.woff2': Buffer.alloc(8), // 无 length 字段
  };
  await assert.rejects(() => assertAssetsValid(Object.keys(files), name => files[name]), /corrupted \(2\/2\)/);
});

test('assertAssetsValid 空资产表直接报错（嵌入目录缺失场景）', async () => {
  await assert.rejects(() => assertAssetsValid(['index.html'], () => Buffer.alloc(0)), /no compressed\/font assets/);
});

test('brotliDecompressSync 与压缩内核一致性（自校验）', () => {
  assert.equal(brotliDecompressSync(brotliCompressSync(PLAIN)).equals(PLAIN), true);
});

// WOFF2 头部：magic(4) + flavor(4) + length@8（uint32 总长）。
function woff2() {
  const b = Buffer.alloc(12 + 10);
  b.write('wOF2', 0);
  b.writeUInt32BE(b.length, 8);
  return b;
}