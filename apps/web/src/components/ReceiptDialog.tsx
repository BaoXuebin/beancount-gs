import { useEffect, useRef, useState } from 'react'
import { ClipboardPaste, FileText, Paperclip, Upload, X } from 'lucide-react'
import { request } from '@/api/client'
import type { components } from '@/api/schema'
import type { Account, Transaction } from '@/api/types'
import { extractFileFromTransfer, formatFileSize, normalizeReceiptFile } from '@/lib/clipboardFile'
import { cn } from '@/lib/utils'
import { AccountPicker } from './AccountPicker'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from './ui/dialog'

type Receipt = components['schemas']['Receipt']
type Preview = { receipt: Receipt; matches: Transaction[]; revision: number }

export function ReceiptDialog({ ledgerId, disabled, onSaved, incomingFile, onIncomingHandled }: {
  ledgerId: string
  disabled: boolean
  onSaved: (message: string) => void
  incomingFile?: File | null
  onIncomingHandled?: () => void
}) {
  const [open, setOpen] = useState(false)
  const [file, setFile] = useState<File>()
  const [imageUrl, setImageUrl] = useState<string>()
  const [dragging, setDragging] = useState(false)
  const [preview, setPreview] = useState<Preview>()
  const [accounts, setAccounts] = useState<Account[]>([])
  const [target, setTarget] = useState('')
  const [changed, setChanged] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const fileInputRef = useRef<HTMLInputElement>(null)
  const acceptSeq = useRef(0)
  const base = '/ledgers/' + ledgerId
  const receipt = preview?.receipt

  function reset(next?: File) {
    acceptSeq.current += 1
    setFile(next)
    setPreview(undefined)
    setTarget('')
    setChanged(false)
    setError('')
  }

  function acceptFile(raw?: File | null) {
    if (!raw || busy) return
    const seq = ++acceptSeq.current
    void normalizeReceiptFile(raw).then(normalized => {
      if (acceptSeq.current !== seq) return
      setFile(normalized)
      setPreview(undefined)
      setTarget('')
      setChanged(false)
      setError('')
    })
  }

  useEffect(() => {
    if (!file || !file.type.startsWith('image/')) {
      setImageUrl(undefined)
      return
    }
    const url = URL.createObjectURL(file)
    setImageUrl(url)
    return () => URL.revokeObjectURL(url)
  }, [file])

  useEffect(() => {
    if (!incomingFile || disabled) return
    setOpen(true)
    acceptFile(incomingFile)
    onIncomingHandled?.()
  }, [incomingFile, disabled])

  useEffect(() => {
    if (!open) return
    const onPaste = (e: ClipboardEvent) => {
      if (busy) return
      const pasted = extractFileFromTransfer(e.clipboardData)
      if (!pasted) return
      e.preventDefault()
      acceptFile(pasted)
    }
    window.addEventListener('paste', onPaste)
    return () => window.removeEventListener('paste', onPaste)
  }, [open, busy])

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
    <Button variant="ghost" size="sm" disabled={disabled} title="上传账单（支持直接 Ctrl+V 粘贴图片或文件）" onClick={() => setOpen(true)}>
      <Paperclip />上传账单
    </Button>
    <Dialog open={open} onOpenChange={value => { if (!busy) { setOpen(value); setDragging(false); reset() } }}>
      <DialogContent className="max-h-[90dvh] overflow-x-hidden overflow-y-auto" onPaste={e => e.stopPropagation()}>
        <DialogHeader>
          <DialogTitle>核对账单</DialogTitle>
          <DialogDescription>选择、拖入或直接粘贴一笔已支付的账单。识别时会将图片或提取的文字发送给当前 AI 服务，确认后才会保存原件到账本，账本成员可下载。</DialogDescription>
        </DialogHeader>
        <input
          ref={fileInputRef}
          type="file"
          aria-label="账单文件"
          className="sr-only"
          disabled={busy}
          accept=".png,.jpg,.jpeg,.pdf,.txt,.csv"
          onChange={e => {
            acceptFile(e.target.files?.[0])
            e.target.value = ''
          }}
        />
        <div
          onDragOver={e => {
            if (busy || !Array.from(e.dataTransfer.types).includes('Files')) return
            e.preventDefault()
            setDragging(true)
          }}
          onDragLeave={e => {
            if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDragging(false)
          }}
          onDrop={e => {
            e.preventDefault()
            setDragging(false)
            if (busy) return
            acceptFile(extractFileFromTransfer(e.dataTransfer))
          }}
          className={cn(
            'min-w-0 overflow-hidden rounded-lg border border-dashed p-3 transition-colors',
            dragging ? 'border-primary bg-primary/5' : 'border-input bg-muted/20',
            busy && 'opacity-60'
          )}
        >
          {!file ? (
            <button
              type="button"
              disabled={busy}
              onClick={() => fileInputRef.current?.click()}
              className="flex w-full flex-col items-center gap-1.5 py-3 text-center text-xs text-muted-foreground hover:text-foreground disabled:pointer-events-none"
            >
              <div className="flex items-center gap-2 text-primary">
                <Upload className="size-4" />
                <ClipboardPaste className="size-4" />
              </div>
              <span className="font-medium text-foreground">点击选择文件、拖拽到此处，或直接 Ctrl+V 粘贴</span>
              <span>支持截图图片或本地文件（PNG、JPEG、PDF、TXT、CSV）</span>
            </button>
          ) : (
            <div className="min-w-0 space-y-2">
              {imageUrl && (
                <img
                  src={imageUrl}
                  alt={file.name}
                  className="max-h-44 w-full rounded-md border bg-background object-contain"
                />
              )}
              <div className="flex min-w-0 items-center gap-2 text-xs">
                <FileText className="size-4 shrink-0 text-primary" />
                <div className="min-w-0 flex-1">
                  <div className="truncate font-medium text-foreground" title={file.name}>{file.name}</div>
                  <div className="truncate text-muted-foreground">{formatFileSize(file.size)} · 可随时 Ctrl+V 粘贴替换</div>
                </div>
                <Button type="button" variant="outline" size="xs" disabled={busy} onClick={() => fileInputRef.current?.click()}>
                  更换
                </Button>
                <Button type="button" variant="ghost" size="icon-xs" aria-label="清除文件" disabled={busy} onClick={() => reset()}>
                  <X />
                </Button>
              </div>
            </div>
          )}
        </div>
        {!preview && <p className="text-xs text-muted-foreground">PNG、JPEG、文字版 PDF 最大 8 MB，UTF-8 文本或 CSV 最大 64 KB。图片需要视觉模型。</p>}
        {preview && receipt && <fieldset disabled={busy} className="grid gap-3 text-sm">
          <div className="grid grid-cols-2 gap-3">
            {([['date','日期'],['payee','商户'],['amount','金额'],['currency','币种']] as const).map(([key,label]) =>
              <label key={key}>{label}<Input value={receipt[key]} type={key === 'date' ? 'date' : 'text'}
                onChange={e => edit(key,e.target.value)} /></label>)}
          </div>
          <label>
            备注（交易明细）
            <Input
              value={receipt.narration ?? ''}
              placeholder="例如：商品明细、消费内容"
              onChange={e => edit('narration', e.target.value)}
            />
          </label>
          {matching ? <>
            <p>发现同日同币种同金额交易。请选择对应交易，仅关联原件。</p>
            {preview.matches.map(t => <label key={t.id} className="flex items-center gap-2 rounded-md border p-3">
              <input type="radio" name="receipt-target" checked={target === t.id} onChange={() => setTarget(t.id)} />
              <span>{t.payee} {t.narration}<br />{t.postings.map(p => p.account).join(' · ')}</span>
            </label>)}
          </> : <>
            {([
              ['debit', '借方（正数）', '输入关键词搜索，如 Expenses:...'],
              ['credit', '贷方（负数）', '输入关键词搜索，如 Assets:...'],
            ] as const).map(([key, label, placeholder]) => <div key={key}>
              {label}
              <AccountPicker accounts={accounts} value={receipt[key]} placeholder={placeholder} onChange={v => edit(key, v)} />
            </div>)}
          </>}
        </fieldset>}
        {error && <p role="alert" className="text-sm text-destructive [overflow-wrap:anywhere]">{error}</p>}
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
