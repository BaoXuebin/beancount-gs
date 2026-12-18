import { useState, type FormEvent } from 'react'
import { Users } from 'lucide-react'
import { request } from '@/api/client'
import type { components } from '@/api/schema'
import { useFetch } from '@/api/useFetch'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Input } from '@/components/ui/input'

type Account = components['schemas']['LocalAccount']

export function UserAccounts() {
  const [open, setOpen] = useState(false)
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <Button variant="outline" onClick={() => setOpen(true)}><Users />用户管理</Button>
      <DialogContent className="max-h-[90dvh] overflow-auto">
        <DialogHeader>
          <DialogTitle>用户管理</DialogTitle>
          <DialogDescription>新用户可以创建自己的账本。共享已有账本，请由所有者在账本设置中添加成员。</DialogDescription>
        </DialogHeader>
        {open && <AccountForm />}
      </DialogContent>
    </Dialog>
  )
}

function AccountForm() {
  const users = useFetch<Account[]>('/users')
  const [existing, setExisting] = useState<Account>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = e.currentTarget
    const data = new FormData(form)
    if (data.get('password') !== data.get('confirm')) return setError('两次输入的密码不一致')
    setBusy(true)
    setError('')
    try {
      await request('/users', {
        method: 'POST',
        body: JSON.stringify({ id: existing?.id, login: data.get('login'), password: data.get('password') }),
      })
      form.reset()
      setExisting(undefined)
      users.refetch()
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败')
    } finally {
      setBusy(false)
    }
  }
  return (
    <>
      <ul className="max-h-48 divide-y overflow-auto text-sm">
        {users.data?.map(u => (
          <li key={u.id} className="flex items-center justify-between gap-2 py-2">
            <span className="truncate">{u.login}</span>
            {u.active ? <span className="text-muted-foreground">{u.is_admin ? '管理员' : '已启用'}</span> :
              <Button size="sm" variant="outline" disabled={busy} onClick={() => { setExisting(u); setError('') }}>启用旧账号</Button>}
          </li>
        ))}
      </ul>
      <form key={existing?.id ?? 'new'} onSubmit={save} className="grid gap-3 border-t pt-4">
        <Label htmlFor="account-login">{existing ? '为旧账号设置登录密码，保留原账本权限' : '新建用户'}</Label>
        <Input id="account-login" name="login" autoComplete="off" required readOnly={!!existing} defaultValue={existing?.login} placeholder="账号（3–32 位）" />
        <Input name="password" type="password" autoComplete="new-password" aria-label="密码" required minLength={12} placeholder="密码（至少 12 个字符，最多 72 字节）" />
        <Input name="confirm" type="password" autoComplete="new-password" aria-label="确认密码" required placeholder="再次输入密码" />
        {(error || users.error) && <p role="alert" className="text-sm text-destructive">{error || users.error}</p>}
        <Button type="submit" disabled={busy}>{existing ? '启用账号' : '创建用户'}</Button>
        {existing && <Button type="button" variant="outline" disabled={busy} onClick={() => setExisting(undefined)}>取消</Button>}
      </form>
    </>
  )
}
