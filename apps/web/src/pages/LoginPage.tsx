import { useState, type FormEvent } from 'react'
import { Navigate } from 'react-router-dom'
import { ArrowRight } from 'lucide-react'
import { useAuth } from '@/auth/AuthContext'
import { ApiError, request } from '@/api/client'
import { useFetch } from '@/api/useFetch'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

export function LoginPage() {
  const { loading, loggedIn } = useAuth()
  const status = useFetch<{ required: boolean; legacy: boolean }>('/setup')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const setup = status.data?.required
  const legacy = status.data?.legacy

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    setError('')
    const form = new FormData(event.currentTarget)
    const password = String(form.get('password'))
    if (setup && password !== form.get('confirm')) return setError('两次输入的密码不一致')
    setBusy(true)
    try {
      await request(setup ? '/setup' : '/auth/local', {
        method: 'POST',
        body: JSON.stringify({
          login: form.get('login'), password,
          ...(setup && { code: form.get('code') }),
        }),
      })
      window.location.replace('/')
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) status.refetch()
      setError(err instanceof ApiError ? err.message : '无法连接服务，请检查网络后重试')
      setBusy(false)
    }
  }

  if (loggedIn && !setup && !status.loading) return <Navigate to="/" replace />
  return (
    <main className="beanly-paper flex min-h-dvh items-center justify-center p-4">
      <section className="w-full max-w-md rounded-3xl border bg-card p-6 shadow-[0_20px_70px_-32px_#07554345] sm:p-9">
        <div className="mb-8 flex items-center gap-3">
          <img width="44" height="44" src="/beanly.svg" alt="" />
          <span className="text-2xl font-semibold tracking-tight">Beanly</span>
          <span className="font-medium tracking-widest text-primary">豆记</span>
        </div>
        {loading || status.loading ? <p role="status">正在连接豆记…</p> : !status.data || status.error ? (
          <div role="alert">无法获取实例状态。<Button variant="outline" onClick={status.refetch}>重试</Button></div>
        ) : (
          <form onSubmit={submit} className="space-y-5">
            <div>
              <h1 className="text-2xl font-semibold">
                {setup ? legacy ? '设置本地管理员' : '创建管理员账号' : '登录豆记'}
              </h1>
              <p className="mt-2 text-sm leading-6 text-muted-foreground">
                {setup ? legacy
                  ? '填写原账号名以保留账本权限。登录后可在用户管理中启用其他账号。'
                  : '首次启动，请设置管理员账号和密码。完成后即可创建或导入第一个账本。'
                  : '使用此实例的本地账号登录。'}
              </p>
            </div>
            <div className="grid gap-2">
              <Label htmlFor="login">{setup ? '管理员账号' : '账号'}</Label>
              <Input id="login" name="login" autoComplete="username" required
                placeholder={setup && !legacy ? '例如 admin' : '输入账号'} />
              {setup && !legacy && (
                <p className="text-xs text-muted-foreground">3–32 位，使用英文字母、数字、下划线、点或短横线，不能以点或短横线开头。</p>
              )}
            </div>
            <div className="grid gap-2">
              <Label htmlFor="password">密码</Label>
              <Input id="password" name="password" type="password" required minLength={setup ? 12 : undefined}
                autoComplete={setup ? 'new-password' : 'current-password'} placeholder={setup ? '至少 12 个字符，最多 72 字节' : '输入密码'} />
            </div>
            {setup && (
              <>
                <div className="grid gap-2">
                  <Label htmlFor="confirm">确认密码</Label>
                  <Input id="confirm" name="confirm" type="password" required autoComplete="new-password" placeholder="再次输入密码" />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="code">一次性初始化码</Label>
                  <Input id="code" name="code" autoComplete="off" type="password" required placeholder="粘贴 32 位初始化码" />
                  <p className="text-xs text-muted-foreground">在后端最近一次启动日志中查找 <code>setup_code</code>。</p>
                </div>
              </>
            )}
            {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
            <div className="flex gap-3">
              <Button type="submit" className="h-11 flex-1" disabled={busy}>
                {busy ? '正在提交…' : setup ? '保存并登录' : '登录'} <ArrowRight />
              </Button>
            </div>
          </form>
        )}
      </section>
    </main>
  )
}
