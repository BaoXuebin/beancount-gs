import { useState } from 'react'
import { Paperclip } from 'lucide-react'
import { request } from '@/api/client'
import type { components } from '@/api/schema'
import type { Account, Transaction } from '@/api/types'
import { AccountPicker } from './AccountPicker'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from './ui/dialog'

type Receipt = components['schemas']['Receipt']
type Preview = { receipt: Receipt; matches: Transaction[]; revision: number }

export function ReceiptDialog({ ledgerId, disabled, onSaved }: {
  ledgerId: string
  disabled: boolean
  onSaved: (message: string) => void
}) {
  const [open, setOpen] = useState(false)
  const [file, setFile] = useState<File>()
  const [preview, setPreview] = useState<Preview>()
  const [accounts, setAccounts] = useState<Account[]>([])
  const [target, setTarget] = useState('')
  const [changed, setChanged] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const base = '/ledgers/' + ledgerId
  const receipt = preview?.receipt
  function reset(next?: File) {
    setFile(next)
    setPreview(undefined)
    setTarget('')
    setChanged(false)
    setError('')
  }
  function edit(key: keyof Receipt, value: string) {
    if (['date', 'amount', 'currency'].includes(key)) {
      setChanged(true)
      setTarget('')
    }
    if (preview) setPreview({ ...preview, receipt: { ...preview.receipt, [key]: value } })
  }
  async function submit() {
    if (!file || busy) return
    setBusy(true)
    setError('')
    try {
      const body = new FormData()
      body.append('file', file)
      if (!preview) {
        const [result, choices] = await Promise.all([
          request<Preview>(base + '/receipts/recognize', { method: 'POST', body }),
          request<Account[]>(base + '/accounts?status=open'),
        ])
        setAccounts(choices)
        setPreview(result)
        return
      }
      body.append('receipt', JSON.stringify(preview.receipt))
      if (changed) {
        setPreview(await request<Preview>(base + '/receipts/recognize', { method: 'POST', body }))
        setChanged(false)
        return
      }
      if (target) body.append('target', target)
      await request(base + '/receipts', { method: 'POST', body, revision: preview.revision })
      onSaved(target ? '凭证已关联到已有交易，未新增交易。' : '账单已入账，原件已关联到交易。')
      reset()
      setOpen(false)
    } catch (e) {
      setError(e instanceof Error ? e.message : '处理失败，请重试')
    } finally {
      setBusy(false)
    }
  }
  const matching = !changed && !!preview?.matches.length
  return <>
    <Button variant="ghost" size="sm" disabled={disabled} onClick={() => setOpen(true)}>
      <Paperclip />上传账单
    </Button>
    <Dialog open={open} onOpenChange={value => { if (!busy) { setOpen(value); reset() } }}>
      <DialogContent className="max-h-[90dvh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>核对账单</DialogTitle>
          <DialogDescription>选择一笔已支付的账单。识别时会将图片或提取的文字发送给当前 AI 服务，确认后才会保存原件到账本，账本成员可下载。</DialogDescription>
        </DialogHeader>
        <Input type="file" aria-label="账单文件" disabled={busy} accept=".png,.jpg,.jpeg,.pdf,.txt,.csv"
          onChange={e => reset(e.target.files?.[0])} />
        {!preview && <p className="text-xs text-muted-foreground">PNG、JPEG、文字版 PDF 最大 8 MB，UTF-8 文本或 CSV 最大 64 KB。图片需要视觉模型。</p>}
        {preview && receipt && <fieldset disabled={busy} className="grid gap-3 text-sm">
          <div className="grid grid-cols-2 gap-3">
            {([['date','日期'],['payee','商户'],['amount','金额'],['currency','币种']] as const).map(([key,label]) =>
              <label key={key}>{label}<Input value={receipt[key]} type={key === 'date' ? 'date' : 'text'}
                onChange={e => edit(key,e.target.value)} /></label>)}
          </div>
          {matching ? <>
            <p>发现同日同币种同金额交易。请选择对应交易，仅关联原件。</p>
            {preview.matches.map(t => <label key={t.id} className="flex items-center gap-2 rounded-md border p-3">
              <input type="radio" name="receipt-target" checked={target === t.id} onChange={() => setTarget(t.id)} />
              <span>{t.payee} {t.narration}<br />{t.postings.map(p => p.account).join(' · ')}</span>
            </label>)}
          </> : <>
            {(['debit','credit'] as const).map(key => <div key={key}>
              {key === 'debit' ? '借方（正数）' : '贷方（负数）'}
              <AccountPicker accounts={accounts} value={receipt[key]} onChange={v => edit(key,v)} />
            </div>)}
          </>}
        </fieldset>}
        {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
        <DialogFooter>
          {preview && <Button variant="outline" disabled={busy} onClick={() => reset(file)}>重新核对</Button>}
          <Button disabled={busy || !file || (matching && !target)} onClick={submit}>
            {busy ? '处理中…' : !preview ? '发送给 AI 识别' : changed ? '重新匹配交易' : matching ? '关联已有交易' : '确认入账并关联原件'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </>
}
