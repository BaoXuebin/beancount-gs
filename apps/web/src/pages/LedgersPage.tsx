import { useState } from 'react'
import { useAuth } from '@/auth/AuthContext'
import { UserAccounts } from '@/components/UserAccounts'
import { Link, Navigate, useNavigate } from 'react-router-dom'
import { ArrowRight, FileArchive, Plus } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { buttonVariants } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { request } from '@/api/client'
import { useFetch } from '@/api/useFetch'
import type { Ledger, LedgerCreate } from '@/api/types'
import { BrandBar } from '@/components/BrandBar'
import { PageLoading } from '@/components/PageLoading'
import { BackupImportDialog } from '@/components/BackupImportDialog'

export function LedgersPage({ autoOpen = false }: { autoOpen?: boolean }) {
  const navigate = useNavigate()
  const { user } = useAuth()
  const ledgers = useFetch<Ledger[]>('/ledgers')

  const [open, setOpen] = useState(false)
  const [importOpen, setImportOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [form, setForm] = useState<Partial<LedgerCreate>>({ operating_currency: 'CNY' })

  const openDialog = () => {
    setError(null)
    setOpen(true)
  }

  const create = async () => {
    if (!form.name?.trim()) {
      setError('请填写账本名称')
      return
    }
    setBusy(true)
    setError(null)
    try {
      const created = await request<Ledger>('/ledgers', {
        method: 'POST',
        body: JSON.stringify({
          name: form.name.trim(),
          operating_currency: form.operating_currency?.trim() || 'CNY',
          ...(form.start_date ? { start_date: form.start_date } : {}),
        }),
      })
      navigate('/ledgers/' + created.id + '/dashboard')
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  if (autoOpen && user && ledgers.data?.length && !ledgers.error && !importOpen) {
    let last = ''
    try { last = localStorage.getItem('beanly.lastLedger.' + user.id) ?? '' } catch { /* storage disabled */ }
    const target = ledgers.data.length === 1 ? ledgers.data[0] : ledgers.data.find(l => l.id === last)
    if (target) return <Navigate to={'/ledgers/' + target.id + '/dashboard'} replace />
  }

  const isEmpty =
    !ledgers.loading && !ledgers.error && ledgers.data != null && ledgers.data.length === 0

  return (
    <div className="flex min-h-screen flex-col">
      <BrandBar
        crumbs={[
          { label: '账本' },
        ]}
      />
      <div className="w-full flex-1 px-4 py-8">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-xl font-semibold">账本</h1>
            <p className="mt-1 text-sm text-muted-foreground">
              管理自己的账本和他人共享给你的账本。
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            {user?.is_admin && <UserAccounts />}
            {!isEmpty && (
              <>
                <button
                  type="button"
                  className={buttonVariants({ variant: 'outline' })}
                  onClick={() => setImportOpen(true)}
                >
                  <FileArchive /> 导入备份
                </button>
                <button type="button" className={buttonVariants()} onClick={openDialog}>
                  <Plus /> 新建账本
                </button>
              </>
            )}
          </div>
        </div>

        {ledgers.loading && ledgers.data == null ? (
          <div className="mt-6">
            <PageLoading />
          </div>
        ) : (
          <>
            {ledgers.error && <p className="text-sm text-destructive">加载失败：{ledgers.error}</p>}
            <div className="mt-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {ledgers.data?.map((ledger) => (
                <Link key={ledger.id} to={`/ledgers/${ledger.id}/dashboard`} className="group">
                  <Card className="h-full transition-colors hover:border-primary">
                    <CardHeader>
                      <div className="flex items-center justify-between">
                        <CardTitle className="text-base">{ledger.name}</CardTitle>
                        <Badge variant="outline">{ledger.operating_currency}</Badge>
                      </div>
                      <CardDescription>
                        {ledger.start_date
                          ? `${ledger.start_date} 至今`
                          : `创建于 ${ledger.created_at?.slice(0, 10) ?? '—'}`}
                      </CardDescription>
                    </CardHeader>
                    <CardContent className="flex items-center justify-between">
                      <span className="text-xs text-muted-foreground">
                        成员 {ledger.member_count ?? 0} · 修订 #{ledger.revision}
                      </span>
                      <span className="inline-flex items-center gap-1 rounded-lg border border-border px-2.5 py-1 text-xs font-medium text-primary transition-colors group-hover:border-primary/50 group-hover:bg-primary/5">
                        打开 <ArrowRight className="size-3" />
                      </span>
                    </CardContent>
                  </Card>
                </Link>
              ))}
            </div>

            {isEmpty && (
              <Card className="mt-6">
                <CardContent className="flex flex-col items-center gap-3 py-12 text-center">
                  <p className="text-sm text-muted-foreground">
                    从空白账本开始，或导入已有的 Beancount ZIP 备份。
                  </p>
                  <button type="button" className={buttonVariants()} onClick={openDialog}>
                    <Plus /> 创建第一个账本
                  </button>
                  <button type="button" className={buttonVariants({ variant: 'outline' })} onClick={() => setImportOpen(true)}>导入备份</button>
                </CardContent>
              </Card>
            )}
          </>
        )}

        <Dialog open={open} onOpenChange={setOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>新建账本</DialogTitle>
              <DialogDescription>创建后你将成为账本所有者，可在账本设置中添加成员。</DialogDescription>
            </DialogHeader>
            <div className="grid gap-4">
              <div className="grid gap-1.5">
                <Label>账本名称</Label>
                <Input
                  value={form.name ?? ''}
                  onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
                  placeholder="如：家庭账本"
                />
              </div>
              <div className="grid gap-1.5">
                <Label>记账币种</Label>
                <Input
                  value={form.operating_currency ?? ''}
                  onChange={(e) =>
                    setForm((prev) => ({ ...prev, operating_currency: e.target.value }))
                  }
                  placeholder="CNY"
                />
              </div>
              <div className="grid gap-1.5">
                <Label>起始日期（可选）</Label>
                <Input
                  type="date"
                  value={form.start_date ?? ''}
                  onChange={(e) => setForm((prev) => ({ ...prev, start_date: e.target.value }))}
                />
              </div>
              {error && <p className="text-sm text-destructive">{error}</p>}
            </div>
            <DialogFooter>
              <button
                type="button"
                className={buttonVariants({ variant: 'outline' })}
                onClick={() => setOpen(false)}
              >
                取消
              </button>
              <button type="button" className={buttonVariants()} disabled={busy} onClick={create}>
                {busy ? '创建中…' : '创建'}
              </button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
        {importOpen && <BackupImportDialog
          open
          onOpenChange={setImportOpen}
          ledgers={(ledgers.data ?? []).filter(l => l.role !== 'viewer')}
          onImported={() => ledgers.refetch()}
        />}
      </div>
    </div>
  )
}
