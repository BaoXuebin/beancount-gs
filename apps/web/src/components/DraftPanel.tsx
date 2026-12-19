import { Plus, Sparkles, Trash2 } from 'lucide-react'
import { blankPosting, type LedgerChat } from './useLedgerChat'
import { buttonVariants } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

export function DraftPanel({ chat }: { chat: LedgerChat }) {
  const { messages, drafts, busy, creating, error, result, selectedCount, toggleAll, createSelected,
    updateDraft, updatePosting, removeDraft, currency } = chat
  return (
    <fieldset disabled={busy || creating} className="min-w-0">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Sparkles className="size-4 text-primary" />
          <span className="text-sm font-medium">待确认草稿</span>
          {drafts.length > 0 && (
            <span className="text-xs text-muted-foreground">
              已勾选 {selectedCount} / {drafts.length}
            </span>
          )}
        </div>
        {drafts.length > 0 && (
          <div className="flex gap-2">
            <button
              type="button"
              className={buttonVariants({ variant: 'outline', size: 'sm' })}
              onClick={toggleAll}
            >
              全选 / 全不选
            </button>
            <button
              type="button"
              className={buttonVariants({ size: 'sm' })}
              disabled={selectedCount === 0 || creating}
              onClick={createSelected}
            >
              {creating ? '入账中…' : '确认入账 ' + selectedCount + ' 笔'}
            </button>
          </div>
        )}
      </div>

      {error && <p className="mb-2 text-sm text-destructive">{error}</p>}
      {result && (
        <div className="mb-2 rounded-lg border border-emerald-600/30 bg-emerald-600/5 px-4 py-3 text-sm">
          <p className="text-emerald-600">已创建 {result.created} 笔交易</p>
          {result.failed.length > 0 && (
            <ul className="mt-2 list-inside list-disc space-y-1 text-destructive">
              {result.failed.map((f, i) => (
                <li key={i}>{f}</li>
              ))}
            </ul>
          )}
        </div>
      )}

      {drafts.length === 0 ? (
        <div className="rounded-lg border border-dashed p-10 text-center text-sm text-muted-foreground">
          {messages.length > 0 ? '当前对话暂无草稿' : '在对话中描述一笔交易，生成后在这里核对。'}
        </div>
      ) : (
        <div className="space-y-3">
          {drafts.map((d, di) => (
            <Card key={d.key} className="border-primary/30">
              <CardHeader className="flex flex-row items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <input
                    type="checkbox"
                    className="size-4 accent-primary"
                    checked={d.checked}
                    onChange={(e) => updateDraft(d.key, { checked: e.target.checked })}
                  />
                  <CardTitle className="text-sm">草稿 {di + 1}</CardTitle>
                </div>
                <button
                  type="button"
                  className="text-muted-foreground hover:text-destructive"
                  title="删除该笔"
                  onClick={() => removeDraft(d.key)}
                >
                  <Trash2 className="size-4" />
                </button>
              </CardHeader>
              <CardContent className="grid gap-3">
                <div className="grid gap-1.5 sm:grid-cols-2">
                  <div className="grid gap-1">
                    <Label>日期</Label>
                    <Input
                      type="date"
                      value={d.date}
                      onChange={(e) => updateDraft(d.key, { date: e.target.value })}
                    />
                  </div>
                  <div className="grid gap-1">
                    <Label>收款方</Label>
                    <Input
                      value={d.payee}
                      onChange={(e) => updateDraft(d.key, { payee: e.target.value })}
                      placeholder="星巴克"
                    />
                  </div>
                  <div className="grid gap-1">
                    <Label>描述</Label>
                    <Input
                      value={d.narration}
                      onChange={(e) => updateDraft(d.key, { narration: e.target.value })}
                      placeholder="咖啡"
                    />
                  </div>
                  <div className="grid gap-1">
                    <Label>标签</Label>
                    <Input
                      value={d.tags}
                      onChange={(e) => updateDraft(d.key, { tags: e.target.value })}
                      placeholder="#Food"
                    />
                  </div>
                </div>

                <div>
                  <Table className="min-w-[460px]">
                    <TableHeader>
                      <TableRow>
                        <TableHead>账户</TableHead>
                        <TableHead className="w-32">金额</TableHead>
                        <TableHead className="w-24">币种</TableHead>
                        <TableHead className="w-10" />
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {d.postings.map((p, pi) => (
                        <TableRow key={pi}>
                          <TableCell>
                            <Input
                              value={p.account}
                              onChange={(e) => updatePosting(d.key, pi, { account: e.target.value })}
                              placeholder="Expenses:Food"
                              className="font-mono"
                            />
                          </TableCell>
                          <TableCell>
                            <Input
                              value={p.number}
                              onChange={(e) => updatePosting(d.key, pi, { number: e.target.value })}
                              placeholder="-120.00"
                              className="font-mono text-right"
                            />
                          </TableCell>
                          <TableCell>
                            <Input
                              value={p.currency}
                              onChange={(e) => updatePosting(d.key, pi, { currency: e.target.value })}
                              placeholder={currency}
                            />
                          </TableCell>
                          <TableCell>
                            <button
                              type="button"
                              className="text-muted-foreground hover:text-destructive"
                              title="删除分录"
                              onClick={() =>
                                updateDraft(d.key, { postings: d.postings.filter((_, j) => j !== pi) })}
                            >
                              <Trash2 className="size-4" />
                            </button>
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                  <button
                    type="button"
                    className={buttonVariants({ variant: 'outline', size: 'sm' })}
                    onClick={() =>
                      updateDraft(d.key, { postings: [...d.postings, blankPosting(currency)] })}
                  >
                    <Plus /> 添加分录
                  </button>
                </div>
              </CardContent>
            </Card>
          ))}
        </div>
      )}
    </fieldset>
  )
}
