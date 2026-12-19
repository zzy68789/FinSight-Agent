// 对比两个生产构建目录的静态产物。每个文件单独压缩，直接依赖不包含运行时动态导入。
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'

function measure(relative) {
  const root = fileURLToPath(new URL(relative, import.meta.url))
  const html = readFileSync(join(root, 'index.html'), 'utf8')
  const paths = readdirSync(root, { recursive: true }).filter((path) => statSync(join(root, path)).isFile())
  const sizes = paths.map((path) => {
    const data = readFileSync(join(root, path))
    return {
      href: '/' + path.split(sep).join('/'),
      bytes: data.length,
      gzip: gzipSync(data, { level: 9 }).length,
    }
  })
  const sum = (rows) => ({
    files: rows.length,
    bytes: rows.reduce((n, f) => n + f.bytes, 0),
    gzip: rows.reduce((n, f) => n + f.gzip, 0),
  })
  return {
    all: sum(sizes),
    jsAndCss: sum(sizes.filter((f) => /\.(js|css)$/.test(f.href))),
    entry: sum(sizes.filter((f) => f.href === '/index.html' || html.includes(f.href))),
  }
}

console.log(JSON.stringify({ vue: measure('../../frontend/dist/'), react: measure('../web/dist/') }, null, 2))
