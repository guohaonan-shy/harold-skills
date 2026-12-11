// node run.mjs <提示词文件> <输入文件> <遍数>：同一份输入原样跑 N 遍，每遍一行译文，最后一行是花费。
import { spawn } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';

const [promptFile, inputFile, n = '1'] = process.argv.slice(2);
const system = readFileSync(promptFile, 'utf8');
const input = readFileSync(inputFile, 'utf8');

const once = () => new Promise((resolve, reject) => {
  const p = spawn('claude', ['-p', '--model', 'haiku', '--system-prompt', system, '--tools', '', '--setting-sources', '', '--strict-mcp-config', '--no-session-persistence', '--output-format', 'json'],
    { cwd: tmpdir(), env: { ...process.env, MAX_THINKING_TOKENS: '0' }, stdio: ['pipe', 'pipe', 'pipe'] });
  let out = '';
  let err = '';
  p.stdout.on('data', (d) => { out += d; });
  p.stderr.on('data', (d) => { err += d; });
  p.on('close', (code) => {
    if (code !== 0) return reject(new Error(err || out));
    const r = JSON.parse(out);
    resolve({ text: r.result.replace(/\s*\n\s*/g, ' '), cost: r.total_cost_usd });
  });
  p.stdin.end(input);
});

let left = Number(n);
let i = 0;
let cost = 0;
await Promise.all(Array.from({ length: Math.min(5, left) }, async () => {
  while (left-- > 0) {
    const r = await once();
    cost += r.cost;
    console.log(`${String(++i).padStart(2)}  ${r.text}`);
  }
}));
console.log(`花费 $${cost.toFixed(4)}`);
