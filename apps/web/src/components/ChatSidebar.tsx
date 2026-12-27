import { ReceiptDialog } from './ReceiptDialog'
import { extractFileFromTransfer } from '@/lib/clipboardFile'
import { useEffect, useRef, useState } from 'react'
import { ArrowUp, ArrowUpRight, Coffee, Layers, ListPlus, MessageSquarePlus, Sparkles, Square, Wallet } from 'lucide-react'
import { Link } from 'react-router-dom'
import { Sidebar, SidebarHeader, SidebarContent, SidebarFooter, SidebarTrigger } from '@/components/ui/sidebar'
import type { FetchState } from '@/api/useFetch'
import { Button, buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { MemoryDialog } from './MemoryDialog'
import { ChatHistoryDialog } from './ChatHistoryDialog'
import type { LedgerChat } from './useLedgerChat'

const examples = [
  { icon: Coffee, text: '早上买咖啡 18 元，微信支付' },
  { icon: Layers, text: '查一下本月的咖啡消费' },
  { icon: ListPlus, text: '帮我创建招商银行储蓄卡、微信和支付宝账户' },
  { icon: Wallet, text: '对比本月和上月的收入、支出与结余' },
]

export function ChatSidebar({ chat, ledgerId, preview, model }: {
  model: FetchState<{ enabled: boolean; admin: boolean }>
  chat: LedgerChat
  ledgerId: string
  preview: (panel: 'review') => void
}) {
  const { messages, busy, input, creating, automatic, pending, error } = chat
  const ready = !model.loading && !model.error && model.data?.enabled
  const field = useRef<HTMLTextAreaElement>(null)
  const end = useRef<HTMLDivElement>(null)
  const [pastedFile, setPastedFile] = useState<File | null>(null)
  const [dragging, setDragging] = useState(false)
  useEffect(() => {
    end.current?.scrollIntoView({ block: 'nearest' })
  }, [messages, busy, error])

  return (
    <Sidebar>
      <SidebarHeader className="h-12 flex-row items-center justify-between border-b px-4">
        <Link to="/ledgers" className="flex items-center gap-2" title="切换账本">
          <img src="/beanly.svg" width="26" height="26" alt="豆记" />
          <span className="text-lg font-semibold tracking-tight">Beanly</span>
          <span className="text-xs tracking-wide text-muted-foreground">Studio</span>
        </Link>
        <div className="flex gap-1">
          {ready && <ChatHistoryDialog ledgerId={ledgerId} disabled={busy || creating} currentId={chat.conversationId} onOpen={chat.openConversation} />}
          {ready && <Button variant="ghost" size="icon-sm" aria-label="新对话" title="新对话" onClick={chat.reset} disabled={busy || creating}><MessageSquarePlus /></Button>}
          <SidebarTrigger title="收起对话" />
        </div>
      </SidebarHeader>
      <SidebarContent className="gap-4 p-4 text-[13px] leading-relaxed" role="log" aria-label="账本对话">
        <div className="flex items-center gap-2 font-semibold"><Sparkles className="size-4 text-primary" />豆记助手<div className="ml-auto flex items-center gap-3 text-xs font-normal text-primary"><MemoryDialog ledgerId={ledgerId} disabled={busy || creating} /></div></div>
        {!ready && (
          <section role="status" className="space-y-3 rounded-xl border bg-card p-4">
            {model.loading ? <p>正在检查模型配置…</p> : model.error ? (
              <>
                <p>无法读取模型配置。</p>
                <Button size="sm" variant="outline" onClick={model.refetch}>重新检查</Button>
              </>
            ) : (
              <>
                <h2 className="font-semibold">尚未配置大模型</h2>
                <p className="text-muted-foreground">
                  {model.data?.admin ? '配置模型后，即可通过对话记账、查流水和分析收支。' : '请联系管理员配置模型，完成后即可开始对话。'}
                </p>
                {model.data?.admin ? (
                  <Link className={buttonVariants({ size: 'sm' })} to={'/ledgers/' + ledgerId + '/settings/ai'}>
                    配置大模型 <ArrowUpRight />
                  </Link>
                ) : <Button size="sm" variant="outline" onClick={model.refetch}>重新检查</Button>}
              </>
            )}
          </section>
        )}
        {ready && messages.length === 0 && (
          <div className="space-y-4">
            <p>告诉我一笔收支，或用 MCP 查询当前账本、分析消费变化。</p>
            <div className="space-y-1.5">
              {examples.map(({ icon: Icon, text }) => (
                <button key={text} type="button" className="flex w-full items-center gap-2 rounded-lg border bg-card px-3 py-2 text-left text-xs leading-5 transition-colors hover:border-primary/40 hover:text-primary"
                  onClick={() => { chat.setInput(text); field.current?.focus() }}>
                  <Icon className="size-3.5 shrink-0 text-primary" />
                  <span className="flex-1">{text}</span>
                  <ArrowUpRight className="size-3.5 text-muted-foreground" />
                </button>
              ))}
            </div>
          </div>
        )}
        {messages.map((m, i) => (
          <div key={i} className={cn('whitespace-pre-wrap [overflow-wrap:anywhere]',
            m.role === 'user' ? 'max-w-[92%] self-end rounded-xl rounded-br-sm bg-accent px-3 py-2 text-accent-foreground' : 'border-l-2 border-primary/40 pl-3')}>
            {m.content}
          </div>
        ))}
        {busy && <p className="animate-pulse text-primary">正在处理…</p>}
        {error && <div role="alert" className="rounded-lg border border-destructive/30 p-3 text-destructive [overflow-wrap:anywhere]">
          {error}
          <Link className="mt-2 block text-primary underline" to={'/ledgers/' + ledgerId + '/settings/ai'}>查看 AI 设置</Link>
        </div>}
        <div ref={end} />
      </SidebarContent>
      {ready && <SidebarFooter className="gap-2 p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]">
        <div className="flex items-center justify-between gap-2 text-xs">
          <div role="group" aria-label="对话策略" className="inline-flex rounded-lg bg-muted p-0.5">
            {[false,true].map(auto => (
              <button key={String(auto)} type="button" aria-pressed={automatic === auto} disabled={busy || creating}
                onClick={() => chat.changeStrategy(auto)}
                className={cn('rounded-md px-2.5 py-1 font-medium disabled:opacity-60', automatic === auto
                  ? 'bg-card text-primary shadow-sm' : 'text-muted-foreground hover:text-foreground')}>
                {auto ? '自动' : '需要确认'}
              </button>
            ))}
          </div>
          {!automatic && !!pending && <button onClick={()=>preview('review')} className="flex items-center gap-1 font-medium text-primary">
            确认区 · {pending} <ArrowUpRight className="size-3.5" />
          </button>}
        </div>
        <div
          onPaste={e => {
            if (busy || creating) return
            const file = extractFileFromTransfer(e.clipboardData)
            if (!file) return
            e.preventDefault()
            setPastedFile(file)
          }}
          onDragOver={e => {
            if (busy || creating || !Array.from(e.dataTransfer.types).includes('Files')) return
            e.preventDefault()
            setDragging(true)
          }}
          onDragLeave={e => {
            if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDragging(false)
          }}
          onDrop={e => {
            e.preventDefault()
            setDragging(false)
            if (busy || creating) return
            const file = extractFileFromTransfer(e.dataTransfer)
            if (file) setPastedFile(file)
          }}
          className={cn(
            'rounded-xl border bg-card p-2 shadow-sm transition-colors focus-within:border-primary/60',
            dragging && 'border-primary bg-primary/5 ring-2 ring-primary/20'
          )}
        >
          <ReceiptDialog
            key={ledgerId}
            ledgerId={ledgerId}
            disabled={busy || creating}
            onSaved={chat.receiptSaved}
            incomingFile={pastedFile}
            onIncomingHandled={() => setPastedFile(null)}
          />
          <textarea ref={field} aria-label="账本消息" value={input} disabled={busy || creating}
            onChange={e => chat.setInput(e.target.value)}
            onKeyDown={e => {
              if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault()
                void chat.send()
              }
            }}
            placeholder={!automatic && pending ? '继续补充，或告诉我哪里需要调整…' : '记账、开户、查流水或分析收支，支持 Ctrl+V 粘贴图片/文件…'}
            className="block min-h-20 w-full resize-none bg-transparent p-1 text-sm outline-none placeholder:text-muted-foreground" />
          <div className="flex items-center justify-between pl-1">
            <span className={cn('text-[11px]', automatic ? 'font-medium text-primary' : 'text-muted-foreground')}>
              {creating ? '正在写入账本…' : automatic ? '新交易和开户会直接写入账本' : '确认后才会写入账本'}
            </span>
            <Button size="icon-sm" className="rounded-full" aria-label={busy ? '停止生成' : '发送'}
              onClick={busy ? chat.stop : chat.send} disabled={!busy && (!input.trim() || creating)}>
              {busy ? <Square /> : <ArrowUp />}
            </Button>
          </div>
        </div>
      </SidebarFooter>}
    </Sidebar>
  )
}
