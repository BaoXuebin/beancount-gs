import type { Transaction } from '@/api/types'

const amounts = new Intl.NumberFormat('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 12 })

// Income is normally a credit and Expenses a debit. Reverse both for cash-flow display.
export function transactionSummary(t: Transaction) {
  const entries = t.postings.filter(p => p.units)
  const flows = entries.filter(p => /^(Income|Expenses):/.test(p.account))
  const leg = flows[0] ?? entries[0]
  if (!leg?.units) return { account: '', amount: '—', flow: 0 }
  const { currency, number } = leg.units
  const value = Number(number)
  if (flows.length > 1) return { account: '多项收支', amount: '查看分录', flow: 0 }
  if (!Number.isFinite(value)) return { account: leg.account, amount: number + ' ' + currency, flow: 0 }
  const flow = flows.length ? -value : 0
  const sign = flow > 0 ? '+' : flow < 0 ? '−' : ''
  const display = flows.length ? Math.abs(value) : value
  return { account: leg.account, amount: sign + amounts.format(display) + ' ' + currency, flow }
}

const RECEIPT_LINK_RE = /^receipt-[a-f0-9]{64}$/

export function receiptIds(t: Transaction): string[] {
  return (t.links ?? []).filter((id) => RECEIPT_LINK_RE.test(id))
}
