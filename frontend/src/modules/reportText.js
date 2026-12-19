// 报告元数据由后端保留在源码里，在呈现给读者时去除。
export function stripReportMarkers(text) {
  return (text || '').replace(/<!--\s*FinSight\s+(?:generation-mode|fallback-reason):.*?-->\s*/g, '')
}

export function formatSource(type) {
  return (
    {
      CNINFO_ANNUAL: '公开年报',
      LOCAL_CONTEXT: '证券主档',
      TUSHARE: 'TuShare',
      PUBLIC_MARKET: '公开行情',
      UPLOADED_REPORT: '个人文档',
      PUBLIC_WEB: '公开网页',
    }[type] ||
    type ||
    '其他来源'
  )
}

export function safeHttpUrl(value) {
  try {
    const url = new URL(value)
    return ['https:', 'http:'].includes(url.protocol) ? url.href : ''
  } catch {
    return ''
  }
}
