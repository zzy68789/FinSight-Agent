const names = {
  OPERATING_REVENUE: '营业收入',
  OPERATING_REVENUE_PRIOR: '上年营业收入',
  NET_PROFIT: '归母净利润',
  NET_PROFIT_PRIOR: '上年归母净利润',
  OPERATING_CASH_FLOW: '经营活动现金流量净额',
  OPERATING_CASH_FLOW_PRIOR: '上年经营活动现金流量净额',
  OPERATING_COST: '营业成本',
  BEGINNING_EQUITY: '期初归母权益',
  ENDING_EQUITY: '期末归母权益',
  TOTAL_ASSETS: '总资产',
  TOTAL_LIABILITIES: '负债合计',
  TOTAL_REVENUE: '营业总收入',
}

// 年报工具使用明确的合并报表口径，第三方指标保留原名。
export function evidenceName(item) {
  return (
    (item.sourceType === 'CNINFO_ANNUAL' && names[item.metricName]) || item.metricName || '证据条目'
  )
}
