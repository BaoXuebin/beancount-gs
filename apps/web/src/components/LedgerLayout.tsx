import { AccountBatch } from './AccountBatch'
import { QueryResults } from './QueryResults'
import { useEffect, useMemo, useState } from 'react'
import { Link, NavLink, Outlet, useLocation, useParams } from 'react-router-dom'
import { ChevronsUpDown, FilePenLine, MessagesSquare, PlugZap, Settings } from 'lucide-react'
import { useAuth } from '@/auth/AuthContext'
import { useFetch } from '@/api/useFetch'
import type { Ledger } from '@/api/types'
import { cn } from '@/lib/utils'
import { SidebarInset, SidebarProvider, SidebarTrigger, useSidebar } from '@/components/ui/sidebar'
import { Skeleton } from '@/components/ui/skeleton'
import { MoreMenu } from './MoreMenu'
import { UserMenu } from './UserMenu'
import { ChatSidebar } from './ChatSidebar'
import { DraftPanel } from './DraftPanel'
import { useLedgerChat, type ChatPanel } from './useLedgerChat'

const panels = [
  ['dashboard', '概览'], ['transactions', '流水'], ['accounts', '账户'], ['stats', '分析'],
]

export function LedgerLayout() {
  const { ledgerId = '' } = useParams()
  const { user } = useAuth()
  const ledger = useFetch<Ledger>('/ledgers/' + ledgerId)
  useEffect(() => {
    if (!user || ledger.data?.id !== ledgerId || ledger.error) return
    try { localStorage.setItem('beanly.lastLedger.' + user.id, ledgerId) } catch { /* storage disabled */ }
  }, [user, ledger.data, ledger.error, ledgerId])

  if (ledger.error) return (
    <div role="alert" className="m-6 rounded-xl border bg-card p-6">
      <p>{ledger.error}</p><Link className="text-primary underline" to="/ledgers">返回账本列表</Link>
    </div>
  )
  if (ledger.data?.id !== ledgerId) return <Skeleton className="m-5 h-44" />
  return (
    <SidebarProvider key={ledgerId} className="h-dvh min-h-0 overflow-hidden">
      <Studio ledger={ledger.data} />
    </SidebarProvider>
  )
}

function Studio({ ledger }: { ledger: Ledger }) {
  const base = '/ledgers/' + ledger.id
  const location = useLocation()
  const model = useFetch<{ enabled: boolean; admin: boolean }>('/settings/ai')
  const panelContext = useMemo(() => ({ ...ledger, refreshModel: model.refetch }), [ledger, model.refetch])
  const { isMobile, open, setOpenMobile } = useSidebar()
  const [preview, setPreview] = useState<ChatPanel>(false)
  const [refresh, setRefresh] = useState(0)
  const canWrite = ledger.role !== 'viewer'
  const showPanel = (panel: ChatPanel) => {
    setPreview(panel)
    if (panel) setOpenMobile(false)
  }
  const chat = useLedgerChat(ledger.id, ledger.operating_currency, showPanel, done => {
    setRefresh(v => v + 1)
    if (done) setPreview(false)
  })
  useEffect(() => {
    if (chat.automatic) setPreview(current => current === 'review' ? false : current)
  }, [chat.automatic])
  useEffect(() => {
    setPreview(false)
    setOpenMobile(false)
  }, [location.pathname, setOpenMobile])

  const tab = (active: boolean) => cn(
    'inline-flex h-10 shrink-0 items-center gap-1.5 border-b-2 px-2 sm:px-3 text-[13px] font-medium transition-colors',
    active ? 'border-primary text-primary' : 'border-transparent text-muted-foreground hover:text-foreground',
  )
  return (
    <>
      {canWrite && <ChatSidebar model={model} ledgerId={ledger.id} chat={chat} preview={showPanel} />}
      <SidebarInset className="min-w-0 overflow-hidden">
        <header className="flex h-12 shrink-0 items-center gap-1 border-b bg-card px-2 sm:gap-3 sm:px-4">
          {canWrite && (!open || isMobile) && <SidebarTrigger title="打开对话栏" />}
          {!canWrite && <img src="/beanly.svg" alt="豆记" width="25" height="25" />}
          <Link to="/ledgers" title="切换账本" className="flex min-w-0 items-center gap-1 rounded-md px-1.5 py-1 text-sm font-medium hover:bg-muted">
            <span className="truncate">{ledger.name}</span><ChevronsUpDown className="size-3.5 shrink-0 text-muted-foreground" />
          </Link>
          <span className="hidden shrink-0 text-xs text-muted-foreground lg:inline">{ledger.operating_currency} · {canWrite ? '可编辑' : '只读'}</span>
          <div className="ml-auto flex shrink-0 items-center gap-1">
            <NavLink to={base + '/settings/integrations'} onClick={() => setPreview(false)}
              className="flex items-center gap-1.5 rounded-md border px-2.5 py-1.5 text-xs font-semibold text-primary hover:bg-accent aria-[current=page]:bg-accent">
              <PlugZap className="size-4" /> MCP <span className="hidden sm:inline">连接</span>
            </NavLink>
            <Link to={base + '/settings'} onClick={() => setPreview(false)} aria-label="账本设置" title="账本设置" className="rounded-md p-2 text-muted-foreground hover:bg-muted"><Settings className="size-4" /></Link>
            <UserMenu align="end" />
          </div>
        </header>
        <nav aria-label="显示面板" className="flex shrink-0 items-center overflow-x-auto border-b bg-card px-1 sm:px-3">
          {chat.query && <button className={tab(preview === 'query')} aria-pressed={preview === 'query'} onClick={() => setPreview('query')}>查询结果</button>}
          {canWrite && !chat.automatic && <button className={tab(preview === 'review')} aria-pressed={preview === 'review'} onClick={() => showPanel('review')}>
            <FilePenLine className="size-3.5" />确认区
            {!!chat.pending && <span className="rounded bg-primary px-1.5 text-[11px] text-primary-foreground">{chat.pending}</span>}
          </button>}
          {panels.map(([path, name]) => (
            <NavLink key={path} to={base + '/' + path} onClick={() => setPreview(false)} className={({ isActive }) => tab(!preview && isActive)}>
              {name}
            </NavLink>
          ))}
          <MoreMenu ledger={ledger} preview={!!preview} tab={tab} onSelect={() => setPreview(false)} />
        </nav>
        {chat.result && !preview && <p role="status" className="bg-accent px-4 py-2 text-xs text-accent-foreground">
          成功入账 {chat.result.created} 笔{chat.result.failed.length > 0 && '，还有未完成的交易'}
        </p>}
        {preview && (
          <div className="min-h-0 flex-1 overflow-auto p-3 pb-20 sm:p-5">
            {preview === 'query' && chat.query && <QueryResults {...chat.query} currency={ledger.operating_currency} />}
            {preview === 'review' && !chat.automatic && (
              <section className="space-y-4">
                <h1 className="text-base font-semibold">确认区 <span className="text-xs font-normal text-muted-foreground">{chat.pending} 项待确认</span></h1>
                {!chat.pending && <p className="rounded-xl border border-dashed p-8 text-center text-sm text-muted-foreground">暂无待确认内容。通过对话记账或开户后，在这里核对并提交。</p>}
                {!!chat.opening.rows.length && <AccountBatch batch={chat.opening} disabled={chat.busy || chat.creating} />}
                {!!chat.drafts.length && <DraftPanel chat={chat} />}
              </section>
            )}
          </div>
        )}
        <div hidden={!!preview} className="studio-panel min-h-0 flex-1 overflow-auto px-3 py-3 pb-20 md:px-5 md:py-4">
          <Outlet key={/\/(dashboard|transactions|accounts|stats)$/.test(location.pathname) ? refresh : undefined} context={panelContext} />
        </div>
        {canWrite && <button type="button" onClick={() => setOpenMobile(true)}
          className="absolute right-4 bottom-4 flex items-center gap-2 rounded-full bg-primary px-4 py-3 text-sm font-medium text-primary-foreground shadow-md md:hidden">
          <MessagesSquare className="size-4" />{chat.busy ? '整理中…' : 'AI 对话'}
        </button>}
      </SidebarInset>
    </>
  )
}
