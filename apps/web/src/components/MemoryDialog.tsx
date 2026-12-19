import { useState } from 'react'
import { Brain, Plus, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { request } from '@/api/client'
import type { AgentMemory } from '@/api/types'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription, DialogFooter } from './ui/dialog'

type Rule = AgentMemory['rules'][number]

function Choice({ label, value, options, onChange }: {
  label: string; value: string; options: string[]; onChange: (s: string) => void
}) {
  return <select aria-label={label} value={value} onChange={e => onChange(e.target.value)}
    className="h-9 w-full min-w-0 truncate rounded-lg border border-input bg-background px-2 text-xs">
    <option value="">{label}</option>
    {value && !options.includes(value) && <option disabled value={value}>不可用 · {value}</option>}
    {options.map(name => <option key={name} value={name}>{name}</option>)}
  </select>
}

export function MemoryDialog({ ledgerId, disabled }: { ledgerId: string; disabled: boolean }) {
  const url = '/ledgers/' + ledgerId + '/ai/memory'
  const [open, setOpen] = useState(false)
  const [data, setData] = useState<AgentMemory>()
  const [saving, setSaving] = useState(false)
  const [clear, setClear] = useState(false)
  const [error, setError] = useState('')
  const payments = data?.accounts.filter(a => !a.startsWith('Expenses:')) ?? []
  const expenses = data?.accounts.filter(a => a.startsWith('Expenses:')) ?? []

  async function load() {
    setOpen(true)
    setClear(false)
    setData(undefined)
    setError('')
    try { setData(await request<AgentMemory>(url)) }
    catch (e) { setError(e instanceof Error ? e.message : '读取失败') }
  }

  function edit(i: number, patch: Partial<Rule>) {
    if (data) setData({ ...data, rules: data.rules.map((r,j) => i === j ? { ...r,...patch } : r) })
  }

  async function save() {
    if (!data || saving) return
    const { learning, payment, rules } = data
    setSaving(true)
    setError('')
    try {
      await request(url, { method: 'PUT', body: JSON.stringify({ learning, payment, rules, clear_learned: clear }) })
      setOpen(false)
      toast.success('已保存本账本的个人记忆')
    } catch (e) { setError(e instanceof Error ? e.message : '保存失败') }
    finally { setSaving(false) }
  }

  return <>
    <button type="button" className="inline-flex items-center gap-1 hover:underline disabled:opacity-50" disabled={disabled} onClick={load}>
      <Brain className="size-3.5" />记忆
    </button>
    <Dialog open={open} onOpenChange={v => !saving && setOpen(v)}>
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>记账记忆</DialogTitle>
          <DialogDescription>仅对你在当前账本生效。记账时会把相关偏好发给已配置的模型，本次明确指定的账户优先。</DialogDescription>
        </DialogHeader>
        {!data && !error && <p className="text-sm">正在读取…</p>}
        {data && <fieldset disabled={saving} className="min-w-0 space-y-4 text-sm">
          <label className="grid items-center gap-2 sm:grid-cols-[8rem_1fr]">
            默认付款账户
            <Choice label="按记账习惯推荐" options={payments} value={data.payment} onChange={payment => setData({ ...data, payment })} />
          </label>
          <section className="space-y-2 border-y py-3">
            <div className="flex items-center justify-between">
              <h3 className="font-medium">商户与关键词</h3>
              <Button size="sm" variant="outline" disabled={data.rules.length >= 50}
                onClick={() => setData({ ...data, rules: [...data.rules, { keyword: '', category: '', payment: '' }] })}><Plus />添加规则</Button>
            </div>
            <p className="text-xs text-muted-foreground">例如「星巴克」对应咖啡支出，「通勤」用交通卡付款。科目和付款账户至少选一项。</p>
            {data.rules.map((r,i) => <div key={i} className="grid grid-cols-[1fr_1fr_2rem] items-center gap-1.5 sm:grid-cols-[1fr_1.3fr_1.3fr_2rem]">
              <Input className="col-span-2 min-w-0 sm:col-span-1" aria-label={'关键词 '+(i+1)} placeholder="商户或关键词" value={r.keyword} maxLength={48} onChange={e => edit(i,{ keyword: e.target.value })} />
              <Choice label="支出科目" options={expenses} value={r.category} onChange={category => edit(i,{ category })} />
              <Choice label="付款账户" options={payments} value={r.payment} onChange={payment => edit(i,{ payment })} />
              <Button className="col-start-3 row-start-1 sm:col-start-4" size="icon-sm" variant="ghost" aria-label={'删除规则 '+(i+1)}
                onClick={() => setData({ ...data, rules: data.rules.filter((_,j) => i !== j) })}><Trash2 /></Button>
            </div>)}
          </section>
          <section className="space-y-2">
            <label className="flex items-center gap-2 font-medium">
              <input className="accent-primary" type="checkbox" checked={data.learning} onChange={e => setData({ ...data, learning: e.target.checked })} />
              自动学习并使用记账习惯
            </label>
            <p className="text-xs leading-relaxed text-muted-foreground">根据最近 200 笔符合条件的支出推荐。至少两笔且选择占比达到三分之二才形成建议。关闭后保留已有记录。</p>
            {!clear && data.learned.map(r => <div key={[r.kind,r.keyword,r.currency].join('/')} className="flex items-start justify-between gap-3 rounded-lg bg-muted/60 px-3 py-2 text-xs">
              <div className="min-w-0 break-all"><strong>{r.keyword || '常用付款'}</strong> · {r.currency}
                <div className="mt-1 text-muted-foreground">{[r.category,r.payment].filter(Boolean).join(' · ')}</div>
              </div>
              <span className="shrink-0 text-muted-foreground">{r.count} 笔样本</span>
            </div>)}
            <button type="button" className="text-xs text-destructive hover:underline" onClick={() => setClear(!clear)}>
              {clear ? '保存后将清除全部学习记录 · 撤销' : '清除自动学习记录'}
            </button>
          </section>
        </fieldset>}
        {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
        <DialogFooter>
          <Button variant="outline" disabled={saving} onClick={() => setOpen(false)}>取消</Button>
          {data ? <Button disabled={saving} onClick={save}>{saving ? '保存中…' : '保存记忆'}</Button> : error && <Button onClick={load}>重试</Button>}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </>
}
