import { useState } from 'react'
import { History } from 'lucide-react'
import { request } from '@/api/client'
import type { ChatConversation } from '@/api/types'
import { Button } from './ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from './ui/dialog'

function formatTime(value: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString('zh-CN', {
    month: 'numeric',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

export function ChatHistoryDialog({ ledgerId, disabled, currentId, onOpen }: {
  ledgerId: string
  disabled: boolean
  currentId: string | null
  onOpen: (id: string) => Promise<void>
}) {
  const [open, setOpen] = useState(false)
  const [items, setItems] = useState<ChatConversation[]>()
  const [error, setError] = useState('')
  const [busyId, setBusyId] = useState<string | null>(null)

  async function load() {
    setOpen(true)
    setItems(undefined)
    setError('')
    try {
      setItems(await request<ChatConversation[]>('/ledgers/' + ledgerId + '/ai/conversations'))
    } catch (err) {
      setError(err instanceof Error ? err.message : '读取失败')
    }
  }

  async function pick(id: string) {
    setBusyId(id)
    setError('')
    try {
      await onOpen(id)
      setOpen(false)
    } catch (err) {
      setError(err instanceof Error ? err.message : '打开失败')
    } finally {
      setBusyId(null)
    }
  }

  return (
    <>
      <Button variant="ghost" size="icon-sm" aria-label="历史对话" title="历史对话"
        disabled={disabled} onClick={load}>
        <History />
      </Button>
      <Dialog open={open} onOpenChange={value => !busyId && setOpen(value)}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>历史对话</DialogTitle>
            <DialogDescription>仅自己可见；可恢复对话内容，待确认分录不会随对话恢复。</DialogDescription>
          </DialogHeader>
          <div className="max-h-[60dvh] space-y-2 overflow-y-auto">
            {!items && !error && <p className="text-sm text-muted-foreground">正在读取…</p>}
            {items?.length === 0 && <p className="py-6 text-center text-sm text-muted-foreground">还没有保存的对话</p>}
            {items?.map(item => (
              <button key={item.id} type="button" disabled={!!busyId}
                onClick={() => pick(item.id)}
                className="flex w-full items-center gap-3 rounded-lg border bg-card px-3 py-2 text-left transition-colors hover:border-primary/40 disabled:opacity-60">
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm font-medium">{item.title}</span>
                  <span className="text-xs text-muted-foreground">{formatTime(item.updated_at)}</span>
                </span>
                {item.id === currentId && <span className="shrink-0 text-xs text-primary">当前</span>}
              </button>
            ))}
          </div>
          {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
          <DialogFooter>
            <Button variant="outline" onClick={() => setOpen(false)}>关闭</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
