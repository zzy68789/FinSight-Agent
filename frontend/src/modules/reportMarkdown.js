import MarkdownIt from 'markdown-it'
import mk from 'markdown-it-katex'
import { stripReportMarkers } from './reportText.js'

const md = new MarkdownIt({ html: false, linkify: true, typographer: true }).use(mk)
const originalLink =
  md.renderer.rules.link_open ||
  ((tokens, index, options, env, self) => self.renderToken(tokens, index, options))
md.renderer.rules.link_open = (tokens, index, options, env, self) => {
  if (!tokens[index].attrGet('href')?.startsWith('#')) {
    tokens[index].attrSet('target', '_blank')
    tokens[index].attrSet('rel', 'noopener noreferrer')
  }
  return originalLink(tokens, index, options, env, self)
}
// 用户查看旧报告时也不自动请求报告里嵌入的外站图片。
md.renderer.rules.image = (tokens, index) => md.utils.escapeHtml(tokens[index]?.content || '')

// 仅转换普通正文里的证据编号，不改代码块、已有链接或原始报告。
md.core.ruler.push('evidence_refs', (state) => {
  for (const block of state.tokens) {
    if (block.type !== 'inline') continue
    let linked = false
    for (const token of block.children || []) {
      if (token.type === 'link_open') linked = true
      if (token.type === 'link_close') linked = false
      if (!linked && token.type === 'text' && /\[E[1-9]\d*\]/.test(token.content)) {
        token.type = 'evidence_content'
      }
    }
  }
})
md.renderer.rules.evidence_content = (tokens, index, options, env) =>
  md.utils
    .escapeHtml(tokens[index].content)
    .replace(
      /\[E([1-9]\d*)\]/g,
      (_, number) => `<a class="fs-evidence-ref" href="${env.prefix}${number}">E${number}</a>`,
    )

/** 共用一套正文和附录渲染规则，跳转地址由查看位置决定。 */
export function reportSections(content, mode = 'archive', reportId = 0) {
  let prefix = mode === 'research' ? '#source-' : '#evidence-'
  if (mode === 'library' && /^[1-9]\d*$/.test(String(reportId)))
    prefix = `/reports/${reportId}#evidence-`
  const raw = stripReportMarkers(content)
  const split = raw.search(/^## 引用与数据快照/m)
  return [
    md.render(split < 0 ? raw : raw.slice(0, split), { prefix }),
    split < 0 ? '' : md.render(raw.slice(split), { prefix }),
  ]
}

export function reportTitle(report) {
  return stripReportMarkers(report?.content).match(/^# (.+)$/m)?.[1] || '研究报告 #' + report?.id
}
