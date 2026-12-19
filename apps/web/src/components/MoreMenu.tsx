import { NavLink, useLocation } from 'react-router-dom'
import {
  BookOpen, CalendarDays, ChevronDown, Coins, DatabaseBackup, FileCode2, FileInput,
  KeyRound, Layers, ListTree, NotebookTabs, ScrollText, Sparkles, type LucideIcon,
} from 'lucide-react'
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem,
  DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger,
} from './ui/dropdown-menu'
import type { Ledger } from '@/api/types'

type Entry = [path: string, label: string, icon: LucideIcon, scope?: string]

export function MoreMenu({ ledger, preview, onSelect, tab }: {
  ledger: Ledger
  preview: boolean
  onSelect: () => void
  tab: (active: boolean) => string
}) {
  const { pathname } = useLocation()
  const base = '/ledgers/' + ledger.id + '/'
  const groups: { title: string; entries: Entry[] }[] = [
    { title: '账本工具', entries: [
      ['currencies', '货币', Coins],
      ['account-types', '账户类型', ListTree],
    ] },
    { title: 'AI 与集成', entries: [
      ['settings/skills', '技能管理', Layers, '按账本启用'],
      ['settings/ai', 'AI 模型', Sparkles, '全局'],
      ['settings/integrations', 'MCP 与 API 密钥', KeyRound, '个人'],
      ['settings/api-docs', 'API 文档与调试', BookOpen],
    ] },
    { title: '功能预览 · 接口待接入', entries: [
      ['templates', '交易模板', NotebookTabs],
      ['events', '事件', CalendarDays],
      ['source', '源文件', FileCode2],
      ['settings/export', '导出与备份', DatabaseBackup],
    ] },
  ]
  if (ledger.role !== 'viewer') groups[0].entries.unshift(['import', '导入流水', FileInput])
  if (ledger.role === 'owner') groups[2].entries.push(['settings/audit', '审计日志', ScrollText])
  const current = groups.flatMap(g => g.entries).find(([path]) => pathname === base + path)
  return <DropdownMenu>
    <DropdownMenuTrigger className={tab(!preview && !!current) + ' sticky right-0 bg-card data-open:text-primary'}>
      更多<ChevronDown className="size-3.5" />
    </DropdownMenuTrigger>
    <DropdownMenuContent align="end" className="w-60">
      {groups.map(({ title, entries }, index) => <DropdownMenuGroup key={title}>
        {index > 0 && <DropdownMenuSeparator />}
        <DropdownMenuLabel>{title}</DropdownMenuLabel>
        {entries.map(([path, label, Icon, scope]) => <DropdownMenuItem key={path} nativeButton={false}
          render={<NavLink to={base + path} end />} onClick={onSelect}
          className="cursor-pointer aria-[current=page]:bg-accent aria-[current=page]:text-primary">
          <Icon />{label}
          {scope && <span className="ml-auto text-xs text-muted-foreground">{scope}</span>}
        </DropdownMenuItem>)}
      </DropdownMenuGroup>)}
    </DropdownMenuContent>
  </DropdownMenu>
}
