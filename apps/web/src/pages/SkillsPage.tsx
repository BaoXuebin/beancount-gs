import { useRef, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, Calculator, Download, Layers, Plus, RefreshCw, Trash2, Upload } from 'lucide-react'
import { toast } from 'sonner'
import { API_BASE, request } from '@/api/client'
import { useFetch } from '@/api/useFetch'
import type { SkillCatalog } from '@/api/types'
import { Button, buttonVariants } from '@/components/ui/button'

type Skill = SkillCatalog['items'][number]
const sources = { builtin: '内置', official: '官方', local: '本地目录', installed: '已上传' }
const titles: Record<string,string> = { bookkeeping: '日常记账', accounts: '账户开设', query: '查账与分析', depreciation: '固定资产折旧' }
const outputs = { drafts: '交易提议', accounts: '开户提议', calls: '只读查询', allocation: '按月分摊 · 交易提议' }

export function SkillsPage() {
  const { ledgerId } = useParams()
  const path = '/ledgers/' + ledgerId + '/skills'
  const download = API_BASE + path + '/depreciation.zip'
  const { data, error, loading, refetch } = useFetch<SkillCatalog>(path)
  const file = useRef<HTMLInputElement>(null)
  const [busy, setBusy] = useState(false)
  const [issue, setIssue] = useState('')
  const official = data?.items.find(s => s.id === 'depreciation')
  const disabled = busy || loading

  async function run(action: () => Promise<unknown>, message: string) {
    if (disabled) return
    setBusy(true)
    setIssue('')
    try {
      await action()
      toast.success(message)
      refetch()
    } catch (e) {
      setIssue(e instanceof Error ? e.message : '操作失败，请重试')
    } finally { setBusy(false) }
  }

  function install(zip?: File) {
    return run(async () => {
      let body: Blob
      if (zip) body = zip
      else {
        const res = await fetch(download)
        if (!res.ok) throw new Error('下载官方插件失败')
        body = await res.blob()
      }
      if (body.size > 1048576) throw new Error('ZIP 大小不能超过 1 MiB')
      await request(path, { method: 'POST', headers: { 'Content-Type': 'application/zip' }, body })
    }, '已安装，请由账本所有者启用')
  }

  function toggle(s: Skill) {
    return run(() => request(path + '/' + s.id, { method: 'PUT', body: JSON.stringify({ enabled: !s.enabled }) }),
      s.enabled ? '本账本已停用' : '本账本已启用')
  }

  function uninstall(s: Skill) {
    if (window.confirm('从整个实例卸载 /' + s.id + '？所有账本将失去此技能，已入账的交易不受影响。')) {
      void run(() => request(path + '/' + s.id, { method: 'DELETE' }), '已从实例卸载')
    }
  }

  return <main className="mx-auto max-w-4xl space-y-4 pb-10 text-sm">
    <Link to={'/ledgers/' + ledgerId + '/settings'} className="inline-flex items-center gap-1 text-xs text-muted-foreground hover:text-primary"><ArrowLeft className="size-3.5" />账本设置</Link>
    <header className="flex flex-wrap items-center gap-2">
      <h1 className="mr-auto text-lg font-semibold">技能管理</h1>
      <Button size="icon-sm" variant="outline" aria-label="刷新技能" disabled={disabled} onClick={refetch}><RefreshCw /></Button>
      {data?.admin && <>
        <input hidden ref={file} type="file" accept=".zip,application/zip" onChange={e => {
          const zip = e.target.files?.[0]
          e.target.value = ''
          if (zip) void install(zip)
        }} />
        <Button size="sm" disabled={disabled} onClick={() => file.current?.click()}><Upload />安装 ZIP</Button>
      </>}
    </header>
    <p className="text-xs leading-relaxed text-muted-foreground">管理员安装和卸载实例插件，账本所有者决定是否启用。只安装可信的 SKILL.md 插件包，最大 1 MiB。自动模式下，交易和开户提议可直接写入。</p>
    {(issue || error) && <p role="alert" className="rounded-lg border border-destructive/40 p-3 text-destructive">{issue || error}</p>}
    {loading && !data && <p>正在加载技能…</p>}
    {data && <>
      <section className="rounded-xl border bg-card">
        <div className="flex items-center gap-2 border-b px-4 py-3">
          <Layers className="size-4 text-primary" /><h2 className="font-semibold">当前账本</h2>
          <span className="ml-auto text-xs text-muted-foreground">已启用 {data.items.filter(s => s.enabled).length} / {data.items.length}</span>
        </div>
        <div className="divide-y">
          {data.items.map(s => <div key={s.id} className="flex flex-wrap items-center gap-3 px-4 py-3">
            <div className="min-w-0 flex-1 basis-56 space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <strong className="break-all">{s.source === 'builtin' || s.source === 'official' ? titles[s.id] : s.id}</strong>
                <code className="break-all text-xs text-primary">/{s.id}</code>
                <span className="rounded bg-muted px-1.5 text-xs">{sources[s.source]}</span>
                <span className="break-all text-xs text-muted-foreground">v{s.version}</span>
              </div>
              <p className="break-words text-xs leading-relaxed">{s.description}</p>
              <p className="break-all text-xs text-muted-foreground">{[outputs[s.output], ...s.tools].join(' · ')}</p>
            </div>
            <div className="ml-auto flex items-center gap-2">
              {(s.source === 'installed' || s.source === 'official') && data.admin &&
                <Button size="icon-sm" variant="ghost" aria-label={'卸载 '+s.id} disabled={disabled} onClick={() => uninstall(s)}><Trash2 /></Button>}
              {data.owner ? <Button size="sm" variant={s.enabled ? 'secondary' : 'outline'} aria-pressed={s.enabled}
                aria-label={(s.enabled ? '停用 ' : '启用 ')+s.id} disabled={disabled} onClick={() => toggle(s)}>
                <span className={'size-1.5 rounded-full ' + (s.enabled ? 'bg-primary' : 'bg-muted-foreground')} />{s.enabled ? '已启用' : '已停用'}
              </Button> : <span className="text-xs">{s.enabled ? '已启用' : '已停用'}</span>}
            </div>
          </div>)}
        </div>
      </section>
      <section className="space-y-3 rounded-xl border bg-accent/30 p-4">
        <div className="flex flex-wrap items-center gap-2">
          <Calculator className="size-4 text-primary" /><h2 className="mr-auto font-semibold">官方插件 · 固定资产折旧</h2>
          <a href={download} download className={buttonVariants({ size: 'sm', variant: 'outline' })}><Download />下载 ZIP</a>
          {!official && data.admin && <Button size="sm" disabled={disabled} onClick={() => install()}><Plus />安装折旧插件</Button>}
        </div>
        {official && official.source !== 'official' && <p role="alert">已有同名技能，请先解决 ID 冲突。</p>}
        <p className="text-xs leading-relaxed">启用后在左侧对话预览直线法折旧表。需要入账时，用「计提 YYYY-MM」开头，指定费用和累计折旧账户。每次只生成一期，支持已结束的月份。</p>
        <code className="block rounded-lg border bg-card p-3 text-xs">/depreciation 电脑原值 12000 元，残值 0，从 2026-01 起分 36 个月折旧</code>
      </section>
    </>}
  </main>
}
