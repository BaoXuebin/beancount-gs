import { useEffect, useState } from 'react'
import { Download, ExternalLink, FileText, Paperclip } from 'lucide-react'
import { buttonVariants } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { API_BASE } from '@/api/client'
import type { Transaction } from '@/api/types'
import { receiptIds } from '@/lib/transactionSummary'

interface TransactionDetailBodyProps {
  ledgerId: string
  t: Transaction
  raw: string | null
  rawLoading: boolean
  rawError: string | null
}

function ReceiptAttachment({ ledgerId, id, index }: { ledgerId: string; id: string; index: number }) {
  const downloadUrl = `${API_BASE}/ledgers/${ledgerId}/receipts/${id}`
  const previewUrl = `${downloadUrl}?inline=1`
  const [kind, setKind] = useState<'loading' | 'image' | 'text' | 'pdf' | 'other' | 'error'>('loading')
  const [imageUrl, setImageUrl] = useState<string | null>(null)
  const [textPreview, setTextPreview] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false
    let objectUrl: string | null = null
    setKind('loading')
    setImageUrl(null)
    setTextPreview(null)
    fetch(previewUrl, { credentials: 'include' })
      .then(async (res) => {
        if (!res.ok) throw new Error(String(res.status))
        const ct = (res.headers.get('content-type') ?? '').toLowerCase()
        if (ct.startsWith('image/')) {
          const blob = await res.blob()
          if (cancelled) return
          objectUrl = URL.createObjectURL(blob)
          setImageUrl(objectUrl)
          setKind('image')
        } else if (ct.startsWith('text/plain')) {
          const text = await res.text()
          if (cancelled) return
          setTextPreview(text)
          setKind('text')
        } else if (ct.startsWith('application/pdf')) {
          if (!cancelled) setKind('pdf')
        } else {
          if (!cancelled) setKind('other')
        }
      })
      .catch(() => {
        if (!cancelled) setKind('error')
      })
    return () => {
      cancelled = true
      if (objectUrl) URL.revokeObjectURL(objectUrl)
    }
  }, [previewUrl])

  return (
    <div className="space-y-2 rounded-lg border bg-muted/20 p-3">
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
        <span className="flex items-center gap-1.5 font-medium text-foreground">
          <Paperclip className="size-3.5 text-primary" />
          凭证原件 {index + 1}
        </span>
        <div className="flex items-center gap-1.5">
          <a
            href={previewUrl}
            target="_blank"
            rel="noreferrer"
            className={buttonVariants({ variant: 'outline', size: 'xs' })}
          >
            <ExternalLink /> 新标签页打开
          </a>
          <a
            href={downloadUrl}
            className={buttonVariants({ variant: 'outline', size: 'xs' })}
          >
            <Download /> 下载原件
          </a>
        </div>
      </div>
      {kind === 'loading' && <Skeleton className="h-32 w-full" />}
      {kind === 'image' && imageUrl && (
        <a href={previewUrl} target="_blank" rel="noreferrer" className="block">
          <img
            src={imageUrl}
            alt={`凭证原件 ${index + 1}`}
            className="max-h-72 w-full rounded-md border bg-background object-contain"
          />
        </a>
      )}
      {kind === 'text' && textPreview != null && (
        <pre className="max-h-48 overflow-auto rounded-md border bg-background p-3 text-xs leading-relaxed">
          {textPreview}
        </pre>
      )}
      {kind === 'pdf' && (
        <div className="flex items-center gap-2 rounded-md border bg-background px-3 py-2 text-xs text-muted-foreground">
          <FileText className="size-4 shrink-0 text-primary" />
          <span>PDF 凭证文件，可点击上方「新标签页打开」预览或下载原件。</span>
        </div>
      )}
      {kind === 'error' && (
        <p className="text-xs text-destructive">凭证原件加载失败，请尝试点击「下载原件」。</p>
      )}
    </div>
  )
}

export function TransactionDetailBody({ ledgerId, t, raw, rawLoading, rawError }: TransactionDetailBodyProps) {
  const receipts = receiptIds(t)
  return (
    <>
      <Card>
        <CardContent className="grid gap-4 pt-6 sm:grid-cols-2">
          <div>
            <p className="text-xs text-muted-foreground">日期</p>
            <p className="mt-0.5 text-sm">{t.date}</p>
          </div>
          <div>
            <p className="text-xs text-muted-foreground">收款方 / 描述</p>
            <p className="mt-0.5 text-sm">
              {t.payee ?? '—'} · {t.narration ?? '—'}
            </p>
          </div>
          <div>
            <p className="text-xs text-muted-foreground">标志</p>
            <p className="mt-0.5 text-sm font-mono">{t.flag ?? '*'}</p>
          </div>
          <div>
            <p className="text-xs text-muted-foreground">交易 ID</p>
            <p className="mt-0.5 break-words font-mono text-sm">{t.id}</p>
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">分录（{t.postings.length} 条）</CardTitle>
        </CardHeader>
        <CardContent>
          <Table className="table-fixed">
            <TableHeader>
              <TableRow>
                <TableHead>账户</TableHead>
                <TableHead className="w-24 text-right">金额</TableHead>
                <TableHead className="w-20">币种</TableHead>
                <TableHead className="w-44">成本 / 汇率</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {t.postings.map((p, i) => (
                <TableRow key={i}>
                  <TableCell className="align-top whitespace-normal">
                    <div className="break-words font-mono">{p.account}</div>
                  </TableCell>
                  <TableCell className="align-top text-right font-mono">{p.units?.number ?? '—'}</TableCell>
                  <TableCell className="align-top">{p.units?.currency ?? '—'}</TableCell>
                  <TableCell className="align-top font-mono">
                    <div className="break-words">
                      {p.cost ? `${p.cost.number} ${p.cost.currency}` : '—'}
                      {p.price ? ` @ ${p.price.number} ${p.price.currency}` : ''}
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </CardContent>
      </Card>

      {receipts.length > 0 && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">附件凭证（{receipts.length} 个）</CardTitle>
          </CardHeader>
          <CardContent className="grid gap-3">
            {receipts.map((id, i) => (
              <ReceiptAttachment key={id} ledgerId={ledgerId} id={id} index={i} />
            ))}
          </CardContent>
        </Card>
      )}

      <Card>
        <CardHeader>
          <CardTitle className="text-base">原始文本（只读）</CardTitle>
          <CardDescription>可切换到「源文件」直接编辑原始 bean 文本</CardDescription>
        </CardHeader>
        <CardContent>
          {rawLoading && <Skeleton className="h-24" />}
          <pre className="max-h-64 overflow-auto rounded-lg bg-muted p-4 text-xs leading-relaxed">
            {raw ?? rawError ?? '—'}
          </pre>
        </CardContent>
      </Card>
    </>
  )
}