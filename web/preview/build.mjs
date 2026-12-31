import { build } from 'esbuild'
import { readFileSync, writeFileSync } from 'node:fs'
import { execFileSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { resolve } from 'node:path'

const dir = fileURLToPath(new URL('.', import.meta.url))
process.chdir(dir)

// 1. Build main UniWorker collaborative workbench prototype -> web/preview.html
const catalog = execFileSync('python3', ['catalog.py'], { encoding: 'utf8' })
const { outputFiles } = await build({
  absWorkingDir: dir,
  entryPoints: ['app.jsx'],
  bundle: true,
  minify: true,
  write: false,
  jsx: 'automatic',
  outfile: 'preview.js',
  define: {
    'process.env.NODE_ENV': '"production"',
    __CATALOG__: catalog.trim(),
  },
})

const get = (ext) => outputFiles.find((f) => f.path.endsWith(ext)).text
const safeCss = get('.css').replace(/<\/(style|head)/gi, '<\\/$1')
const safeJs = get('.js').replace(/<\/(script|head)/gi, '<\\/$1')

writeFileSync(
  '../preview.html',
  `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>UniWorker · 协作工作台</title><style>${safeCss}</style></head><body><div id="root"></div><script>${safeJs}</script></body></html>`,
)

// 2. Sync uniworker-agent local console UI -> web/agent-preview.html & Go embed file
const agentHtml = readFileSync('agent_ui.html', 'utf8')
if (agentHtml.includes('`')) {
  throw new Error('agent_ui.html must not contain backticks (embedded as Go raw string literal)')
}
writeFileSync('../agent-preview.html', agentHtml)
writeFileSync(
  resolve(dir, '../../server/cmd/uniworker-agent/localui_html.go'),
  `package main\n\n// localUIHTML is generated from web/preview/agent_ui.html by web/preview/build.mjs.\n// It contains no backticks so it can live in a Go raw string.\nconst localUIHTML = \`${agentHtml}\`\n`,
)
