import { useEffect, useRef } from 'react'
import { ArrowUp, ArrowUpRight, Coffee, Layers, MessageSquarePlus, Sparkles, Square, Wallet } from 'lucide-react'
import { Link } from 'react-router-dom'
import { Sidebar, SidebarHeader, SidebarContent, SidebarFooter, SidebarTrigger } from '@/components/ui/sidebar'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import type { LedgerChat } from './useLedgerChat'

const examples = [
  { icon: Coffee, text: '早上买咖啡 18 元，微信支付' },
  { icon: Layers, text: '午饭 32 元，打车 26 元，都用支付宝' },
  { icon: Wallet, text: '今天工资到账 12000 元，存入银行卡' },
]

export function ChatSidebar({ chat, ledgerId, preview }: {
  chat: LedgerChat
  ledgerId: string
  preview: () => void
}) {
  const { messages, busy, input, creating, drafts, error } = chat
  const field = useRef<HTMLTextAreaElement>(null)
  const end = useRef<HTMLDivElement>(null)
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
          <Button variant="ghost" size="icon-sm" aria-label="新对话" title="新对话" onClick={chat.reset} disabled={busy || creating}><MessageSquarePlus /></Button>
          <SidebarTrigger title="收起对话" />
        </div>
      </SidebarHeader>
      <SidebarContent className="gap-4 p-4 text-[13px] leading-relaxed" role="log" aria-label="记账对话">
        <div className="flex items-center gap-2 font-semibold"><Sparkles className="size-4 text-primary" />AI 记账</div>
        {messages.length === 0 && (
          <div className="space-y-4">
            <p>今天有哪些收支？可以一次说几笔，生成草稿后再一起确认。</p>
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
        {busy && <p className="animate-pulse text-primary">正在整理交易…</p>}
        {error && <div role="alert" className="rounded-lg border border-destructive/30 p-3 text-destructive [overflow-wrap:anywhere]">
          {error}
          <Link className="mt-2 block text-primary underline" to={'/ledgers/' + ledgerId + '/settings/ai'}>查看 AI 设置</Link>
        </div>}
        <div ref={end} />
      </SidebarContent>
      <SidebarFooter className="gap-2 p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]">
        {!!drafts.length && (
          <button onClick={preview} className="flex items-center justify-between rounded-lg bg-accent px-3 py-2 text-xs font-medium text-accent-foreground">
            查看 {drafts.length} 笔待确认草稿 <ArrowUpRight className="size-4" />
          </button>
        )}
        <div className="rounded-xl border bg-card p-2 shadow-sm focus-within:border-primary/60">
          <textarea ref={field} aria-label="记账消息" value={input} disabled={busy || creating}
            onChange={e => chat.setInput(e.target.value)}
            onKeyDown={e => {
              if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault()
                void chat.send()
              }
            }}
            placeholder={drafts.length ? '继续补充，或告诉我哪里需要调整…' : '描述一笔或多笔交易…'}
            className="block min-h-20 w-full resize-none bg-transparent p-1 text-sm outline-none placeholder:text-muted-foreground" />
          <div className="flex items-center justify-between pl-1">
            <span className="text-[11px] text-muted-foreground">确认后才会写入账本</span>
            <Button size="icon-sm" className="rounded-full" aria-label={busy ? '停止生成' : '发送'}
              onClick={busy ? chat.stop : chat.send} disabled={!busy && (!input.trim() || creating)}>
              {busy ? <Square /> : <ArrowUp />}
            </Button>
          </div>
        </div>
      </SidebarFooter>
    </Sidebar>
  )
}
