// 只下载明确选择的公开原件或模型，核对固定摘要后再落盘。拒绝覆盖同名的其他文件。
import { createHash, randomUUID } from 'node:crypto'
import { createReadStream } from 'node:fs'
import { link, mkdir, readFile, rm } from 'node:fs/promises'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { execFile } from 'node:child_process'
import { promisify } from 'node:util'

const [kind,...flags]=process.argv.slice(2)
const root=fileURLToPath(new URL('..',import.meta.url))
const run = promisify(execFile)

async function sha256(path) {
  const hash = createHash('sha256')
  for await (const chunk of createReadStream(path)) hash.update(chunk)
  return hash.digest('hex')
}

async function prepare(dir, name, url, digest) {
  const output = join(dir,name)
  const current = await sha256(output).catch(e=>{
    if(e.code!=='ENOENT') throw e
  })
  if(current===digest) return console.log('SHA-256 通过', name)
  if(current) throw Error(name+' 已存在但与固定版本不符，请核实来源')
  if(flags.includes('--verify')) throw Error('缺少 '+name)
  await mkdir(dir, {recursive:true})
  const temp=output+'.part-'+randomUUID()
  try {
    console.log('正在下载', name)
    await run('curl', ['--disable','--proto','=https','--proto-redir','=https','-fsSL',
      '--retry','3','--connect-timeout','30','--max-time','1800','--output',temp,url])
    if(await sha256(temp)!==digest) throw Error(name+' 摘要不符，未安装')
    await link(temp,output)
    console.log('SHA-256 通过',name)
  } finally {
    await rm(temp,{force:true})
  }
}

if(!['filings','extra','model'].includes(kind) || flags.some(f=>f!=='--verify')) {
  throw Error('用法：node scripts/assets.mjs filings|extra|model [--verify]')
}
if(kind!=='model'){
  const folder=resolve(process.env.FILINGS_DIR || join(root,'.filings'))
  const list=kind==='extra'?'backend/src/test/resources/filings/extra.json':'backend/src/main/resources/filings/annual.json'
  const rows=JSON.parse(await readFile(join(root,list),'utf8'))
  if(kind==='filings')rows.push({
    ticker:'600600',year:2025,
    url:'https://static.cninfo.com.cn/finalpage/2026-03-27/1225036286.PDF',
    sha256:'0d7e078c96df8cccaa6a4d835532e39d6ffb7ce7ccc0c8e5be72e62b25bb1a72'
  })
  for(const {ticker, year,url,sha256} of rows) {
    if (!/^\d{6}$/.test(ticker) || !Number.isInteger(year) || !/^https:\/\/static\.cninfo\.com\.cn\/finalpage\//.test(url)) throw Error('原件清单格式错误')
    await prepare(folder,ticker+'-'+year+'.pdf',url,sha256)
  }
} else {
  const endpoint=new URL(process.env.HF_ENDPOINT||'https://huggingface.co')
  if(endpoint.protocol!=='https:' || endpoint.username || endpoint.password) throw Error('HF_ENDPOINT 应为 HTTPS 站点')
  const name='Qwen3-1.7B-Q4_K_M.gguf'
  const repo='/unsloth/Qwen3-1.7B-GGUF/resolve/d7f544eead698dbd1f15126ef60b45a1e1933222/'
  await prepare(join(root,'local-model'),name,endpoint.origin+repo+name,
    'b139949c5bd74937ad8ed8c8cf3d9ffb1e99c866c823204dc42c0d91fa181897')
}
