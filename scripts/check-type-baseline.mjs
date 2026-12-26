// 类型基线门禁：跑 vue-tsc，与 type-baseline.json 比对。
// 只允许基线内存量错误存在；新增错误即失败（退出码 1），基线错误被修复则提示可收紧。
// 用法：node scripts/check-type-baseline.mjs [--update]  (--update 重写基线，需人工评审)
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const frontend = path.join(root, 'frontend');
const baselinePath = path.join(frontend, 'type-baseline.json');
const update = process.argv.includes('--update');

let out = '';
try {
  out = execFileSync(process.execPath, [path.join(frontend, 'node_modules', 'vue-tsc', 'bin', 'vue-tsc.js'), '--noEmit'], {
    cwd: frontend, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024, stdio: ['ignore', 'pipe', 'pipe'],
  });
} catch (e) {
  out = (e.stdout || '') + (e.stderr || '');
  if (!/error TS/.test(out)) { console.error(out); process.exit(2); }
}

const re = /^(\S+)\((\d+),(\d+)\): error (TS\d+): (.*)$/;
// 错误消息里可能带仓库绝对路径（本机盘符 / CI runner 路径），归一化后再比签名，
// 否则同一条错误在不同平台会被判成“新增”。
const norm = (s) => s.replace(/(?:[A-Za-z]:[\/\\]TIMDFT|\/home\/runner\/work\/[^\/\\]+\/[^\/\\]+)[\/\\]/g, '<root>/');
const current = new Set();
for (const line of out.split(/\r?\n/)) {
  const m = line.match(re);
  if (m) current.add(`${m[1]}|${m[4]}|${norm(m[5])}`);
}

if (update) {
  fs.writeFileSync(baselinePath, JSON.stringify([...current].sort(), null, 1));
  console.log(`baseline updated: ${current.size} entries`);
  process.exit(0);
}

const baseline = new Set(JSON.parse(fs.readFileSync(baselinePath, 'utf8')));
const added = [...current].filter(k => !baseline.has(k));
const fixed = [...baseline].filter(k => !current.has(k));

console.log(`typecheck: current=${current.size} baseline=${baseline.size} added=${added.length} fixed=${fixed.length}`);
if (fixed.length) console.log(`提示: ${fixed.length} 条基线错误已修复，可运行 --update 收紧基线（需评审）`);
if (added.length) {
  console.error('新增类型错误（门禁失败）:');
  for (const k of added.slice(0, 40)) console.error('  + ' + k);
  if (added.length > 40) console.error(`  … 其余 ${added.length - 40} 条`);
  process.exit(1);
}
console.log('TYPE BASELINE GATE: PASS');
