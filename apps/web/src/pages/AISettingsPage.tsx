import { useOutletContext } from 'react-router-dom'
import { useEffect, useState } from 'react'
import { ApiError, request } from '@/api/client'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

const endpoints: Record<string,string> = {
  openai:'https://api.openai.com/v1', deepseek:'https://api.deepseek.com/v1',
  ollama:'http://localhost:11434/v1', compatible:'',
}
type Settings = {admin:boolean; provider:string; model:string; base_url:string; has_key:boolean; enabled:boolean}
const path = '/settings/ai'

export function AISettingsPage() {
  const { refreshModel } = useOutletContext<{ refreshModel: () => void }>()
  const [saved,setSaved] = useState<Settings>()
  const [form,setForm] = useState<Settings>()
  const [key,setKey] = useState('')
  const [editing,setEditing] = useState(false)
  const [reload,setReload] = useState(0)
  const [models,setModels] = useState<string[]>([])
  const [listing,setListing] = useState(false)
  const [hint,setHint] = useState('')
  const [testing,setTesting] = useState(false)
  const [tested,setTested] = useState('')
  const [busy,setBusy] = useState(false)
  const [error,setError] = useState('')
  const [success,setSuccess] = useState(false)
  function load(s:Settings) {
    setSaved(s)
    setForm({...s,provider:s.provider || 'openai'})
    setKey('')
  }
  useEffect(()=>{
    request<Settings>(path).then(load).catch(e=>setError(e instanceof ApiError && e.status === 404
      ? '未找到模型设置接口，请检查后端版本和 API 代理地址。'
      : e.message))
  },[])
  const keep = saved?.has_key && form?.provider === saved.provider && form?.base_url === saved.base_url
  const provider = form?.provider
  const base = form?.base_url
  useEffect(()=>{
    setModels([])
    setHint('')
    setListing(false)
    if (!form?.admin || editing || !base?.trim() || !provider) return
    if (!keep && !key.trim() && ['openai','deepseek'].includes(provider)) {
      setHint('填写 API Key 后自动获取模型列表')
      return
    }
    const controller = new AbortController()
    const { signal } = controller
    const timer = window.setTimeout(async ()=>{
      setListing(true)
      try {
        const res = await request<{ models:string[] }>(path+'/models',{
          method:'POST', signal, body:JSON.stringify({provider,base_url:base,api_key:key})
        })
        if (signal.aborted) return
        setModels(res.models)
        setHint(res.models.length ? '已获取 '+res.models.length+' 个模型，可从列表选择或手动输入' : '服务未返回模型，可手动输入模型 ID')
      } catch(e) {
        if (!signal.aborted) setHint((e instanceof Error ? e.message : '获取列表失败')+'，可手动输入模型 ID')
      } finally {
        if (!signal.aborted) setListing(false)
      }
    },250)
    return ()=>{ window.clearTimeout(timer); controller.abort() }
  },[form?.admin,provider,base,keep,key,editing,reload])

  async function testConnection() {
    if (!form) return
    setTesting(true)
    setSuccess(false)
    setTested('')
    setError('')
    try {
      const {provider,model,base_url} = form
      const res = await request<{latency_ms:number}>(path+'/test',{
        method:'POST',body:JSON.stringify({provider,model,base_url,api_key:key})
      })
      setTested(model+' 测试通过 · '+res.latency_ms+' ms')
    } catch(e) { setError(e instanceof Error ? e.message : '连接测试失败') }
    finally { setTesting(false) }
  }

  return <div className="max-w-2xl space-y-4">
    <h1 className="text-base font-semibold">全局 AI 模型设置</h1>
    <p className="text-sm text-muted-foreground">所有账本共用此模型。对话、待确认草稿和查询结果可能发送到所选服务。使用本地模型可让数据留在自托管环境。</p>
    {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
    {form && !form.admin && <p className="text-sm">{form.enabled ? form.provider+' · '+form.model : '尚未配置模型'} · 请联系管理员修改</p>}
    {form?.admin && <form onChange={()=>{setSuccess(false);setTested('');setError('')}} onSubmit={async e=>{
      e.preventDefault()
      if (testing || busy) return
      setTested('')
      setBusy(true)
      setError('')
      setSuccess(false)
      try {
        const {provider,model,base_url}=form
        load(await request<Settings>(path,{method:'PUT',body:JSON.stringify({provider,model,base_url,api_key:key})}))
        refreshModel()
        setSuccess(true)
      } catch(e) {setError(e instanceof Error ? e.message : '保存失败')}
      finally {setBusy(false)}
    }}>
      <fieldset disabled={busy || testing} className="grid gap-4 rounded-xl border bg-card p-4 text-sm sm:grid-cols-2">
        <label className="grid gap-2 sm:col-span-2">提供商
          <select className="h-9 rounded-lg border bg-background px-2" value={form.provider} onChange={e=>{
            const provider=e.target.value
            setForm({...form,provider,base_url:endpoints[provider],model:''})
            setKey('')
          }}>
            <option value="openai">OpenAI</option><option value="deepseek">DeepSeek</option>
            <option value="ollama">Ollama</option><option value="compatible">OpenAI 兼容服务</option>
          </select>
        </label>
        <label className="grid gap-2 sm:col-span-2">API 根地址<Input type="url" onFocus={()=>setEditing(true)} onBlur={()=>setEditing(false)} required value={form.base_url} placeholder="https://example.com/v1" onChange={e=>{setForm({...form,base_url:e.target.value});setKey('')}}/>
          <span className="text-xs text-muted-foreground">由服务端访问，自动追加 /chat/completions</span>
        </label>
        {form.provider!=='ollama' && <label className="grid gap-2 sm:col-span-2">API Key<Input type="password" onFocus={()=>setEditing(true)} onBlur={()=>setEditing(false)} autoComplete="new-password" value={key} placeholder={keep?'已配置，留空保留原密钥':'填写服务密钥'} onChange={e=>setKey(e.target.value)}/></label>}
        <div className="grid gap-2 sm:col-span-2">
          <div className="flex items-center justify-between">
            <label htmlFor="model-id">模型名称</label>
            <Button type="button" variant="ghost" size="sm" disabled={listing || !form.base_url.trim()} onClick={()=>setReload(n=>n+1)}>
              {listing ? '获取中…' : '刷新列表'}
            </Button>
          </div>
          <Input id="model-id" list="model-options" autoComplete="off" required value={form.model}
            placeholder="选择模型或输入模型 ID" onChange={e=>setForm({...form,model:e.target.value})}/>
          <datalist id="model-options">{models.map(id=><option key={id} value={id}/>)}</datalist>
          <span role="status" className="text-xs text-muted-foreground">{listing ? '正在获取模型列表…' : hint}</span>
        </div>
        <p className="text-xs text-muted-foreground sm:col-span-2">保存后立即生效，优先于 config.yaml。密钥以明文存入服务器 SQLite 数据库，请保护数据库及备份。</p>
        <div className="flex items-center gap-3 sm:col-span-2">
          <Button type="button" variant="outline" disabled={!form.model.trim() || !form.base_url.trim()} onClick={testConnection}>
            {testing?'测试中…':'测试连接'}
          </Button>
          <Button type="submit">{busy?'保存中…':'保存配置'}</Button>
          {success && <span role="status" className="text-primary">已保存 · {saved?.model}</span>}
        </div>
        <p className="text-xs text-muted-foreground sm:col-span-2">测试会发送一条不含账本数据的短请求，可能产生少量费用。</p>
        {tested && <p role="status" className="text-sm text-primary sm:col-span-2">{tested}</p>}
      </fieldset>
    </form>}
  </div>
}
