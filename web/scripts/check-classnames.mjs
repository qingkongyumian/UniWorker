// 护栏：扫描 src 下所有 className 里的类名 token，必须在样式表里有定义。
// 背景：曾出现「功能正常但样式整段被误删」的事故，改 CSS 后必须能立刻发现。
// 用法：cd web && node scripts/check-classnames.mjs
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';

const CSS_FILES = ['src/styles.css', 'src/components/markdown.css'];
const SRC_DIR = 'src';

// 已知的「不是类名」或「历史遗留无定义」的 token，不算回归：
// - 模板字符串里的比较值（s.kind === 'tool'、tab === 'mcp'、os === 'linux' 等）
// - 动态前缀（edge-${railEdge}）与工牌组件里没有样式定义的标记位（front）
// - 组件内部拼接的动态类名（pill s-${tone}）
const ALLOW = new Set([
  'edge-',
  'front',
  'hitl',
  'linux',
  'mcp',
  'muted',
  'online',
  'runtime',
  's-',
  'settings',
  'tool',
  'win',
]);

const defined = new Set();
for (const f of CSS_FILES) {
  for (const m of readFileSync(f, 'utf8').matchAll(/\.([a-zA-Z][a-zA-Z0-9_-]*)/g)) defined.add(m[1]);
}

function matchBrace(src, i) {
  let depth = 0;
  while (i < src.length) {
    const ch = src[i];
    if (ch === '"' || ch === "'" || ch === '`') {
      const q = ch;
      i++;
      while (i < src.length) {
        if (src[i] === '\\') {
          i += 2;
          continue;
        }
        if (q === '`' && src[i] === '$' && src[i + 1] === '{') {
          i = matchBrace(src, i + 1);
          continue;
        }
        if (src[i] === q) break;
        i++;
      }
      i++;
      continue;
    }
    if (ch === '{') depth++;
    else if (ch === '}') {
      depth--;
      if (depth === 0) return i;
    }
    i++;
  }
  return i;
}

function collect(src, i, end, out) {
  while (i < end) {
    const ch = src[i];
    if (ch === '"' || ch === "'") {
      const q = ch;
      let k = i + 1;
      let buf = '';
      while (k < end && src[k] !== q) {
        if (src[k] === '\\') k++;
        buf += src[k];
        k++;
      }
      out.push(buf);
      i = k + 1;
      continue;
    }
    if (ch === '`') {
      let k = i + 1;
      let buf = '';
      while (k < end) {
        if (src[k] === '\\') {
          k += 2;
          continue;
        }
        if (src[k] === '`') break;
        if (src[k] === '$' && src[k + 1] === '{') {
          const close = matchBrace(src, k + 1);
          collect(src, k + 2, close, out);
          k = close + 1;
          continue;
        }
        buf += src[k];
        k++;
      }
      out.push(buf);
      i = k + 1;
      continue;
    }
    i++;
  }
}

const files = [];
const walk = (d) => {
  for (const e of readdirSync(d)) {
    const p = join(d, e);
    if (statSync(p).isDirectory()) walk(p);
    else if (/\.tsx?$/.test(p)) files.push(p);
  }
};
walk(SRC_DIR);

const missing = new Map();
for (const f of files) {
  const src = readFileSync(f, 'utf8');
  const re = /className\s*=\s*/g;
  let m;
  while ((m = re.exec(src))) {
    const start = m.index + m[0].length;
    const c = src[start];
    const out = [];
    if (c === '"' || c === "'") {
      let k = start + 1;
      while (k < src.length && src[k] !== c) k++;
      out.push(src.slice(start + 1, k));
      re.lastIndex = k + 1;
    } else if (c === '{') {
      const close = matchBrace(src, start);
      collect(src, start + 1, close, out);
      re.lastIndex = close + 1;
    } else continue;
    for (const s of out) {
      for (const tok of s.split(/\s+/)) {
        if (!/^[a-z][a-zA-Z0-9_-]*$/.test(tok)) continue;
        if (defined.has(tok) || ALLOW.has(tok)) continue;
        if (!missing.has(tok)) missing.set(tok, new Set());
        missing.get(tok).add(f);
      }
    }
  }
}

if (missing.size === 0) {
  console.log(`OK：${files.length} 个文件里的 className token 都有样式定义`);
  process.exit(0);
}

console.error('以下 className token 在样式表里没有定义（可能是样式被误删）：');
for (const [tok, fs] of [...missing].sort()) console.error(' -', tok, '←', [...fs].join(', '));
process.exit(1);
