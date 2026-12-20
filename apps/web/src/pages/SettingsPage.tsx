import { useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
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
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { request } from '@/api/client'
import { useFetch } from '@/api/useFetch'
import type { Ledger, Membership } from '@/api/types'
import { LoadingHint } from '@/components/LoadingHint'

export function SettingsPage() {
  const { ledgerId = '' } = useParams()
  const navigate = useNavigate()
  const ledger = useFetch<Ledger>(`/ledgers/${ledgerId}`)
  const members = useFetch<Membership[]>(`/ledgers/${ledgerId}/members`)
  const [memberOpen, setMemberOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [member, setMember] = useState({ login: '', role: 'editor' })

  const removeLedger = async () => {
    setBusy(true)
    setError(null)
    try {
      await request(`/ledgers/${ledgerId}?confirm=true`, { method: 'DELETE' })
      navigate('/ledgers')
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
      setDeleteOpen(false)
    } finally {
      setBusy(false)
    }
  }


  const removeMember = async (m: Membership) => {
    if (!window.confirm('确定移除 ' + m.login + ' 对此账本的访问权限？')) return
    setBusy(true)
    setError(null)
    setNotice(null)
    try {
      await request('/ledgers/' + ledgerId + '/members/' + m.user_id, { method: 'DELETE' })
      members.refetch()
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  const saveMember = async () => {
    setBusy(true)
    setError(null)
    setNotice(null)
    try {
      await request(`/ledgers/${ledgerId}/members`, {
        method: 'POST',
        body: JSON.stringify(member),
      })
      setMemberOpen(false)
      setNotice(`已更新 ${member.login}（${member.role}）`)
      members.refetch()
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  const l = ledger.data

  return (
    <div>
      {ledger.loading && <LoadingHint className="mb-2" />}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold">账本设置</h1>
          <p className="mt-1 text-sm text-muted-foreground">账本「{l?.name ?? '…'}」 · 我的角色 {l?.role === 'owner' ? '所有者' : l?.role === 'editor' ? '编辑者' : '只读成员'}</p>
        </div>
      </div>

      {notice && <p className="mt-4 text-sm text-emerald-600">{notice}</p>}
      {error && <p className="mt-4 text-sm text-destructive">{error}</p>}

      {ledger.loading && <Skeleton className="mt-6 h-48" />}
      {ledger.error && <p className="mt-6 text-sm text-destructive">加载失败：{ledger.error}</p>}
      {l && (
        <>
          <Card className="mt-6">
            <CardHeader>
              <CardTitle className="text-base">基本信息</CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4 sm:grid-cols-2">
              <div>
                <p className="text-xs text-muted-foreground">账本名称</p>
                <p className="mt-0.5 text-sm">{l.name}</p>
              </div>
              <div>
                <p className="text-xs text-muted-foreground">记账本位币</p>
                <p className="mt-0.5 text-sm">{l.operating_currency}</p>
              </div>
              <div>
                <p className="text-xs text-muted-foreground">起始日期</p>
                <p className="mt-0.5 text-sm">{l.start_date ?? '—'}</p>
              </div>
              <div>
                <p className="text-xs text-muted-foreground">期初权益账户</p>
                <p className="mt-0.5 font-mono text-sm">{l.opening_balances ?? 'Equity:OpeningBalances'}</p>
              </div>
              <div>
                <p className="text-xs text-muted-foreground">修订号</p>
                <p className="mt-0.5 text-sm">#{l.revision}</p>
              </div>
              <div>
                <p className="text-xs text-muted-foreground">写前备份</p>
                <p className="mt-0.5 text-sm">{l.is_bak ? '已开启（Git 快照）' : '已关闭'}</p>
              </div>
            </CardContent>
          </Card>

          <Card className="mt-4">
            <CardHeader>
              <CardTitle className="text-base">成员</CardTitle>
              <CardDescription>只有所有者可添加成员或调整角色。</CardDescription>
            </CardHeader>
            <CardContent>
              {members.loading && <Skeleton className="h-20" />}
              {!members.loading && members.error && (
                <p className="text-sm text-destructive">加载失败：{members.error}</p>
              )}
              {members.data && (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>用户</TableHead>
                      <TableHead>角色</TableHead>
                      <TableHead>{l.role === 'owner' && '操作'}</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {members.data.map((m) => (
                      <TableRow key={m.user_id}>
                        <TableCell>{m.display_name && m.display_name !== m.login ? m.display_name + " (@" + m.login + ")" : m.login}</TableCell>
                        <TableCell>{m.role}</TableCell>
                        <TableCell>
                          {l.role === 'owner' && m.role !== 'owner' && (
                            <div className="flex gap-3">
                              <button disabled={busy} className="text-primary" onClick={() => {
                                setError(null)
                                setMember({ login: m.login, role: m.role })
                                setMemberOpen(true)
                              }}>修改角色</button>
                              <button disabled={busy} className="text-destructive" onClick={() => removeMember(m)}>移除</button>
                            </div>
                          )}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
              {l.role === 'owner' && <div className="mt-3">
                <button
                  type="button"
                  className={buttonVariants({ variant: 'outline', size: 'sm' })}
                  onClick={() => {
                    setError(null)
                    setMember({ login: '', role: 'viewer' })
                    setMemberOpen(true)
                  }}
                >
                  + 添加成员
                </button>
              </div>}
            </CardContent>
          </Card>

          {l.role === 'owner' && (
            <Card className="mt-4">
              <CardHeader>
                <CardTitle className="text-base">危险区</CardTitle>
                <CardDescription>删除账本需二次确认，仅所有者可执行。</CardDescription>
              </CardHeader>
              <CardContent>
                <button
                  type="button"
                  className={buttonVariants({ variant: 'destructive', size: 'sm' })}
                  disabled={busy}
                  onClick={() => {
                    setError(null)
                    setDeleteOpen(true)
                  }}
                >
                  删除账本
                </button>
              </CardContent>
            </Card>
          )}

        </>
      )}

      <Dialog open={memberOpen} onOpenChange={(o) => !o && setMemberOpen(false)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>设置账本成员</DialogTitle>
            <DialogDescription>填写已启用的本地账号，保存后立即生效。已有成员将更新角色。</DialogDescription>
          </DialogHeader>
          <div className="grid gap-4">
            <div className="grid gap-1.5">
              <Label>本地账号</Label>
              <Input
                value={member.login}
                onChange={(e) => setMember((f) => ({ ...f, login: e.target.value }))}
                placeholder="输入一个账号"
              />
            </div>
            <div className="grid gap-1.5">
              <Label>角色</Label>
              <select className="h-9 rounded-lg border bg-background px-2" value={member.role}
                onChange={e => setMember(f => ({ ...f, role: e.target.value }))}>
                <option value="viewer">只读 · 查看账本</option>
                <option value="editor">编辑 · 查看和修改账本</option>
              </select>
              {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
            </div>
          </div>
          <DialogFooter>
            <button
              type="button"
              className={buttonVariants({ variant: 'outline' })}
              onClick={() => setMemberOpen(false)}
            >
              取消
            </button>
            <button type="button" className={buttonVariants()} disabled={busy} onClick={saveMember}>
              {busy ? '保存中…' : '保存权限'}
            </button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={deleteOpen} onOpenChange={(o) => !o && setDeleteOpen(false)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>删除账本</DialogTitle>
            <DialogDescription>
              此操作不可恢复，将删除账本文件、快照与元数据。确认继续？
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <button
              type="button"
              className={buttonVariants({ variant: 'outline' })}
              onClick={() => setDeleteOpen(false)}
            >
              取消
            </button>
            <button
              type="button"
              className={buttonVariants({ variant: 'destructive' })}
              disabled={busy}
              onClick={removeLedger}
            >
              {busy ? '删除中…' : '确认删除'}
            </button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

    </div>
  )
}
