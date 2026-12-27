import { useState } from 'react'
import { Link, useOutletContext } from 'react-router-dom'
import { ArrowRight, ArrowDownLeft, ArrowUpRight, Eye, EyeOff, Paperclip, ReceiptText, ShieldAlert } from 'lucide-react'
import type { InsightsResponse, Ledger, StatsPoint, TransactionListResponse } from '@/api/types'
import { useFetch } from '@/api/useFetch'
import { RecordActions } from '@/components/RecordActions'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'
import { receiptIds, transactionSummary } from '@/lib/transactionSummary'

const money = new Intl.NumberFormat('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })

function lastSixMonths() {
  const now = new Date()
  return Array.from({ length: 6 }, (_, i) => {
    const date = new Date(now.getFullYear(), now.getMonth() - 5 + i, 1)
    return date.getFullYear() + '-' + String(date.getMonth() + 1).padStart(2, '0')
  })
}

function monthlyAmount(points: StatsPoint[] | null, month: string) {
  return Number(points?.find(p => p.date === month)?.amount ?? 0)
}

export function DashboardPage() {
  const ledger = useOutletContext<Ledger>()
  const base = '/ledgers/' + ledger.id
  const [months] = useState(lastSixMonths)
  const [selected, setSelected] = useState(5)
  const [hidden, setHidden] = useState(false)
  const [revision, setRevision] = useState(0)
  const month = months[selected]
  const balance = useFetch<Record<string, string>>(base + '/stats/total', undefined, revision)
  const income = useFetch<StatsPoint[]>(base + '/stats/account-trend?type=month&account=Income', undefined, revision)
  const expense = useFetch<StatsPoint[]>(base + '/stats/account-trend?type=month&account=Expenses', undefined, revision)
  const series = months.map(date => ({
    date,
    income: -monthlyAmount(income.data, date),
    expense: monthlyAmount(expense.data, date),
  }))
  const current = series[selected]
  const max = Math.max(1, ...series.flatMap(p => [Math.abs(p.income), Math.abs(p.expense)]))
  const assets = Number(balance.data?.Assets ?? 0)
  const liabilities = -Number(balance.data?.Liabilities ?? 0)
  const format = (n: number) => hidden ? '••••••' : Number.isFinite(n) ? money.format(n || 0) : '—'
  const trendError = income.error || expense.error || !Number.isFinite(max)
  const trendReady = !!income.data && !!expense.data && !trendError
  const panel = 'min-w-0 rounded-xl border bg-card p-3 sm:p-4'

  return (
    <div className="space-y-3">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-base font-semibold">财务概览</h1>
        {ledger.role !== 'viewer' && <RecordActions ledgerId={ledger.id} onSaved={() => {
          setSelected(5)
          setRevision(v => v + 1)
        }} />}
      </header>
      <div className="grid gap-3 lg:grid-cols-[minmax(0,4fr)_minmax(0,6fr)]">
        <section className="relative isolate flex min-h-36 flex-col justify-between overflow-hidden rounded-xl bg-[#075543] p-4 text-white sm:p-4">
          <svg aria-hidden="true" className="pointer-events-none absolute -top-10 -right-28 -z-10 w-96 text-[#aef3ad]/20" viewBox="0 0 400 280" fill="none" stroke="currentColor">
            {Array.from({ length: 16 }, (_, i) => <path key={i} transform={'translate(' + i * 6 + ' ' + i * 4 + ')'} d="M-10 -10C210 55 75 223 254 156S335 54 430 89" />)}
          </svg>
          <div className="flex items-center gap-3 text-sm">
            净资产 · {ledger.operating_currency}
            <button type="button" aria-label={hidden ? '显示概览金额' : '隐藏概览金额'} onClick={() => setHidden(!hidden)} className="rounded-full p-2 hover:bg-white/10">
              {hidden ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
            </button>
          </div>
          {balance.error ? <p role="alert">资产汇总加载失败</p> : !balance.data ? <Skeleton className="h-10 w-40 bg-white/15" /> : (
            <>
              <p className="my-2 text-3xl font-semibold tracking-tight [overflow-wrap:anywhere]">{format(assets - liabilities)}</p>
              <dl className="grid grid-cols-2 gap-4 border-t border-white/20 pt-3">
                <div><dt className="text-xs text-emerald-100">总资产</dt><dd className="mt-1 break-all font-medium">{format(assets)}</dd></div>
                <div><dt className="text-xs text-emerald-100">总负债</dt><dd className="mt-1 break-all font-medium">{format(liabilities)}</dd></div>
              </dl>
            </>
          )}
        </section>
        <section className={panel}>
          <div className="flex items-center justify-between gap-2">
            <h2 className="text-sm font-semibold">近半年收支</h2>
            <Link to={base + '/stats'} className="flex items-center gap-1 text-sm text-primary">查看分析 <ArrowRight className="size-4" /></Link>
          </div>
          {trendError ? <p role="alert" className="mt-6 text-sm text-destructive">无法读取月度收支，请检查账本统计。</p>
            : !trendReady ? <Skeleton className="mt-4 h-44" /> : (
            <>
              <dl className="my-2 grid grid-cols-3 gap-2 text-xs">
                {[
                  { name: '收入', value: current.income, color: 'bg-primary' },
                  { name: '支出', value: current.expense, color: 'bg-[#d89449]' },
                  { name: '结余', value: current.income - current.expense, color: '' },
                ].map(m => (
                  <div key={m.name}>
                    <dt className="flex items-center gap-1.5 text-muted-foreground">{m.color && <span className={cn('size-2 rounded-full', m.color)} />}{m.name}</dt>
                    <dd className="mt-1 break-all text-sm font-semibold sm:text-base">{format(m.value)}</dd>
                  </div>
                ))}
              </dl>
              <div role="group" aria-label="选择统计月份" className="flex gap-1">
                {series.map((p, i) => (
                  <button key={p.date} type="button" onClick={() => setSelected(i)} aria-pressed={selected === i}
                    aria-label={p.date + ' 收入 ' + format(p.income) + ' 支出 ' + format(p.expense)}
                    className={cn('flex min-w-0 flex-1 flex-col items-center gap-1 rounded-md py-1 text-xs hover:bg-muted', i === selected ? 'bg-accent font-semibold text-primary' : 'text-muted-foreground')}>
                <span className="flex h-14 w-full items-end justify-center gap-1 border-b sm:h-16">
                      {[p.income, p.expense].map((value, j) => (
                        <span key={j} className={cn('w-1/4 max-w-5 rounded-t-sm', j ? 'bg-[#d89449]' : 'bg-primary')}
                          style={{ height: hidden || !value ? 0 : Math.max(2, Math.abs(value) / max * 94) + '%', opacity: i === selected ? 1 : 0.55 }} />
                      ))}
                    </span>
                    {Number(p.date.slice(5))} 月
                  </button>
                ))}
              </div>
              {series.some(p => p.income < 0 || p.expense < 0) && <p className="mt-2 text-xs text-muted-foreground">柱高按绝对值显示，退款和冲销保留原符号。</p>}
            </>
          )}
        </section>
      </div>
      <MonthlyActivity key={month} base={base} month={month} revision={revision} hidden={hidden} />
    </div>
  )
}

function MonthlyActivity({ base, month, revision, hidden }: { base: string; month: string; revision: number; hidden: boolean }) {
  const recent = useFetch<TransactionListResponse>(base + '/transactions?limit=10&order=desc&month=' + month, undefined, revision)
  const insights = useFetch<InsightsResponse>(base + '/ai/insights?month=' + month, undefined, revision)
  return (
    <>
      {!hidden && !!insights.data?.insights.length && (
        <details className="rounded-xl border bg-card text-sm">
          <summary className="flex cursor-pointer items-center gap-3 px-4 py-3">
            <ShieldAlert className="size-4 shrink-0 text-amber-600" />
            <span className="flex-1">{insights.data.insights[0].message}</span>
            <span className="shrink-0 text-primary">本月提醒 ({insights.data.insights.length})</span>
          </summary>
          <ul className="divide-y border-t px-4">
            {insights.data.insights.map((item, i) => <li key={i} className="py-2">{item.message}</li>)}
          </ul>
        </details>
      )}
      <section className="rounded-xl border bg-card px-4 py-1">
        <header className="flex items-center justify-between py-2.5">
          <h2 className="text-sm font-semibold">{month.replace('-', ' 年 ')} 月流水</h2>
          <Link to={base + '/transactions?month=' + month} className="flex items-center gap-1 text-sm text-primary">全部流水 <ArrowRight className="size-4" /></Link>
        </header>
        {recent.error ? <p role="alert" className="py-6 text-sm text-destructive">{recent.error}</p> :
          !recent.data ? <Skeleton className="mb-4 h-28" /> : !recent.data.items.length ? (
            <p className="py-10 text-center text-sm text-muted-foreground">这个月还没有流水</p>
          ) : recent.data.items.map(t => {
            const { account, amount, flow } = transactionSummary(t)
            const attachments = receiptIds(t).length
            const Icon = flow > 0 ? ArrowDownLeft : flow < 0 ? ArrowUpRight : ReceiptText
            return (
              <Link key={t.id} to={base + '/transactions/' + t.id} className="flex items-center gap-2.5 border-t py-2 text-[13px] hover:text-primary">
                <span className={cn('grid size-7 shrink-0 place-items-center rounded-full', flow > 0 ? 'bg-accent text-primary' : 'bg-muted text-muted-foreground')}><Icon className="size-4" /></span>
                <div className="min-w-0 flex-1 lg:grid lg:grid-cols-2 lg:items-center">
                  <p className="flex items-center gap-1.5 truncate font-medium">
                    <span className="truncate">{t.payee || t.narration || '未命名交易'}</span>
                    {attachments > 0 && (
                      <span
                        className="inline-flex shrink-0 items-center gap-0.5 text-xs font-normal text-muted-foreground"
                        title={`含 ${attachments} 个附件凭证`}
                      >
                        <Paperclip className="size-3.5" />
                        {attachments > 1 && <span>{attachments}</span>}
                      </span>
                    )}
                  </p>
                  <p className="mt-0.5 truncate text-xs text-muted-foreground">{t.date.slice(5)} · {account || '无金额分录'}</p>
                </div>
                <span className={cn('max-w-[51%] text-right font-medium break-all', flow > 0 && 'text-primary')}>{hidden ? '••••••' : amount}</span>
              </Link>
            )
          })}
      </section>
    </>
  )
}
