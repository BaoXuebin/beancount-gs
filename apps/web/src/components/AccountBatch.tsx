import { useState } from 'react'
import { Plus, Trash2 } from 'lucide-react'
import { request } from '@/api/client'
import type { AccountOpenBatchResult, AiAccountSuggestion } from '@/api/types'
import { Button } from './ui/button'
import { Input } from './ui/input'

type Row = { account: string; currency: string }

export async function writeAccounts(ledgerId: string, rows: AiAccountSuggestion[]) {
  const now = new Date()
  const opened_on = new Date(now.getTime() - now.getTimezoneOffset()*60000).toISOString().slice(0,10)
  const accounts = rows.map(row => ({opened_on, account: row.account.trim(), currency: row.currency?.trim() || undefined}))
  const seen = new Set<string>()
  for (const [i, row] of accounts.entries()) {
    if (!/^(Assets|Liabilities|Equity|Expenses|Income)(:[^:\s]+)+$/.test(row.account)) {
      throw new Error('第 ' + (i+1) + ' 行的账户名称不完整，例如 Assets:Bank:招商银行')
    }
    if (seen.has(row.account)) {
      throw new Error('账户重复，请合并或删除重复行 · ' + row.account)
    }
    seen.add(row.account)
  }
  const base = '/ledgers/' + ledgerId
  const { revision } = await request<{revision:number}>(base + '/revision')
  const res = await request<AccountOpenBatchResult>(base + '/accounts/batch', {
    method: 'POST', revision, body: JSON.stringify({accounts}),
  })
  const skipped = res.skipped?.map(s => s.account).join('、')
  return '已创建 ' + res.created.length + ' 个账户' + (skipped ? '，跳过已有账户 ' + skipped : '')
}

export function useAccountBatch(ledgerId: string, onDone: (message: string) => void) {
  const [rows, setRows] = useState<Row[]>([])
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  function replace(items: AiAccountSuggestion[]) {
    setRows(items.map(({account, currency}) => ({account, currency: currency ?? ''})))
    setError('')
    setNotice('')
  }

  async function submit() {
    if (saving || !rows.length) return
    setSaving(true)
    setError('')
    try {
      const message = await writeAccounts(ledgerId, rows)
      setRows([])
      setNotice(message)
      onDone(message)
    } catch (err) {
      setError(err instanceof Error ? err.message : '开户失败，请重试')
    } finally {
      setSaving(false)
    }
  }
  return {rows, replace, saving, error, notice, submit}
}

export function AccountBatch({batch, disabled = false}: {
  batch: ReturnType<typeof useAccountBatch>
  disabled?: boolean
}) {
  const {rows, replace, saving, error, notice, submit} = batch
  function update(index: number, patch: Partial<Row>) {
    replace(rows.map((row,i) => i === index ? {...row,...patch} : row))
  }
  return <fieldset disabled={disabled || saving} className="min-w-0 space-y-3 rounded-xl border bg-card p-3">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h2 className="text-sm font-semibold">待创建账户 · {rows.length}</h2>
      <Button type="button" size="sm" disabled={!rows.length || saving || disabled} onClick={submit}>
        {saving ? '创建中…' : '确认开户'}
      </Button>
    </div>
    {notice && <p role="status" className="text-sm text-primary">{notice}</p>}
    {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
    {rows.length > 0 && <div className="grid grid-cols-[minmax(0,1fr)_26%_2rem] items-center gap-2 text-xs text-muted-foreground">
      <span>账户名称</span><span>币种（可选）</span><span />
      {rows.map((row,i)=><div key={i} className="contents">
        <Input aria-label={'账户名称 '+(i+1)} value={row.account} placeholder="Assets:Bank:招商银行" onChange={e=>update(i,{account:e.target.value})}/>
        <Input aria-label={'币种 '+(i+1)} value={row.currency} placeholder="CNY" onChange={e=>update(i,{currency:e.target.value})}/>
        <Button type="button" variant="ghost" size="icon-sm" aria-label={'移除账户 '+(i+1)} onClick={()=>replace(rows.filter((_,j)=>j!==i))}><Trash2 /></Button>
      </div>)}
    </div>}
    <Button type="button" size="sm" variant="outline" onClick={()=>replace([...rows,{account:'',currency:''}])}>
      <Plus />添加一行
    </Button>
    <p className="text-xs text-muted-foreground">开户日期默认为今天。多个币种用英文逗号分隔，已有账户会跳过。</p>
  </fieldset>
}
