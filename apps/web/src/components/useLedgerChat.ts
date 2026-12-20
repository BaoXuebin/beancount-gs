import { useAccountBatch, writeAccounts } from './AccountBatch'
import type { AiAccountSuggestion } from '@/api/types'
import { useEffect, useRef, useState } from 'react'
import { ApiError, request } from '@/api/client'
import type {
  AiRecordBatchResult,
  AgentTask,
  ChatConversation,
  ChatConversationDetail,
  Transaction,
  TransactionCreate,
} from '@/api/types'

interface ChatMsg {
  role: 'user' | 'assistant'
  content: string
}

interface DraftPosting {
  account: string
  number: string
  currency: string
}

interface DraftItem {
  key: string
  checked: boolean
  date: string
  payee: string
  narration: string
  tags: string
  postings: DraftPosting[]
}

export function blankPosting(currency: string): DraftPosting {
  return { account: '', number: '', currency }
}

function toDraftItem(t: Transaction, currency: string): Omit<DraftItem, 'key' | 'checked'> {
  return {
    date: t.date,
    payee: t.payee ?? '',
    narration: t.narration ?? '',
    tags: (t.tags ?? []).join(', '),
    postings: t.postings.map((p) => ({
      account: p.account,
      number: p.units?.number ?? '',
      currency: p.units?.currency ?? currency,
    })),
  }
}

function mergeDrafts(prev: DraftItem[], txns: Transaction[], currency: string): DraftItem[] {
  const byId = new Map(prev.map(row => [row.key, row]))
  return txns.map(t => ({
    ...toDraftItem(t, currency),
    key: t.id || (crypto.randomUUID ? crypto.randomUUID() : String(Math.random())),
    checked: byId.get(t.id)?.checked ?? true,
  }))
}

function toTransaction(d: DraftItem, currency: string): TransactionCreate {
  return {
    date: d.date,
    flag: '*',
    payee: d.payee || undefined,
    narration: d.narration || undefined,
    tags: d.tags
      .split(/[,，\s]+/)
      .map((x) => x.replace(/^#/, ''))
      .filter(Boolean),
    postings: d.postings
      .filter((p) => p.account.trim())
      .map((p) => ({
        account: p.account.trim(),
        ...(p.number ? { units: { number: p.number, currency: p.currency || currency } } : {}),
      })),
  }
}

export type QueryPanel = { tool: string; args: Record<string,string> | null; rows: string[][]; total: number }

export type ChatPanel = false | 'review' | 'query'

export function useLedgerChat(ledgerId: string, currency: string, showPanel: (panel: ChatPanel) => void, onCreated: (done: boolean) => void) {
  const [automatic, setAutomatic] = useState(false)
  const [query, setQuery] = useState<{question:string; panels:QueryPanel[]; notes:string} | null>(null)
  const [messages, setMessages] = useState<ChatMsg[]>([])
  const [drafts, setDrafts] = useState<DraftItem[]>([])
  const [input, setInput] = useState('')
  const [busy, setBusy] = useState(false)
  const [posting, setCreating] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [result, setResult] = useState<{ created: number; failed: string[] } | null>(null)
  const [conversationId, setConversationId] = useState<string | null>(null)

  const chatUrl = '/ledgers/' + ledgerId + '/ai/record/chat'
  const abortRef = useRef<AbortController | null>(null)
  const session = useRef(0)

  useEffect(() => () => abortRef.current?.abort(), [])
  const historyStart = useRef(0)
  const task = useRef<AgentTask>({})
  const reviewTask = useRef<AgentTask>({})

  useEffect(() => {
    let cancelled = false
    const seq = ++session.current
    request<ChatConversation[]>('/ledgers/' + ledgerId + '/ai/conversations')
      .then(async (list) => {
        if (cancelled || seq !== session.current || list.length === 0) return
        const detail = await request<ChatConversationDetail>(
          `/ledgers/${ledgerId}/ai/conversations/${list[0].id}`,
        )
        if (cancelled || seq !== session.current) return
        setConversationId(detail.id)
        setMessages(detail.messages.map((m) => ({ role: m.role, content: m.content })))
        historyStart.current = 0
        task.current = {}
        reviewTask.current = {}
      })
      .catch(() => {
        // 历史记录读取失败不应阻塞新对话
      })
    return () => {
      cancelled = true
    }
  }, [ledgerId])

  const opening = useAccountBatch(ledgerId, message => {
    historyStart.current = messages.length + 1
    task.current = { ...task.current, account: undefined }
    setMessages(prev => [...prev, {role:'assistant',content:message}])
    onCreated(!drafts.length)
  })
  const creating = posting || opening.saving

  const pending = drafts.length + opening.rows.length

  function changeStrategy(auto: boolean) {
    if (busy || creating || auto === automatic) return
    historyStart.current = messages.length
    if (auto) reviewTask.current = task.current
    task.current = auto ? {} : reviewTask.current
    setAutomatic(auto)
    setResult(null)
    setError(null)
    if (!auto && pending) showPanel('review')
  }

  const send = async () => {
    const text = input.trim()
    if (!text || busy || creating) return
    session.current++
    const nextMessages = [...messages, { role: 'user' as const, content: text }]
    setMessages(nextMessages)
    setInput('')
    setBusy(true)
    setError(null)
    setResult(null)
    const controller = new AbortController()
    abortRef.current = controller
    try {
      const res = await request<Partial<AiRecordBatchResult> & { conversation_id?: string; task?: AgentTask; panels?: QueryPanel[]; accounts?: AiAccountSuggestion[] }>(chatUrl, {
        method: 'POST',
        body: JSON.stringify({
          conversation_id: conversationId ?? undefined,
          task: task.current,
          messages: nextMessages.slice(historyStart.current).slice(-12),
          accounts: automatic ? [] : opening.rows,
          drafts: automatic ? [] : drafts.map(d => ({...toTransaction(d, currency), id: d.key})),
        }),
        signal: controller.signal,
      })
      if (controller.signal.aborted) return
      if (res.conversation_id) setConversationId(res.conversation_id)
      task.current = res.task ?? {}
      if (automatic && (res.accounts?.length || res.drafts?.length)) {
        setBusy(false)
        historyStart.current = nextMessages.length + 1
        task.current = {query: task.current.query}
        if (res.accounts?.length) {
          setCreating(true)
          let content: string
          try {
            content = await writeAccounts(ledgerId, res.accounts)
            onCreated(true)
          } catch (err) {
            opening.replace([...opening.rows, ...res.accounts])
            content = '自动开户失败。' + (err instanceof Error ? err.message : '') + ' 切换到「需要确认」可检查清单。'
          } finally {
            setCreating(false)
          }
          setMessages([...nextMessages, {role:'assistant', content}])
        } else {
          await saveTransactions(mergeDrafts([], res.drafts!, currency), true)
        }
        return
      }
      setMessages((prev) => [...prev, { role: 'assistant', content: res.notes || '确认区已更新。' }])
      if (!automatic && res.accounts) {
        opening.replace(res.accounts)
        showPanel('review')
        return
      }
      if (res.panels?.length) {
        setQuery({question:text, panels:res.panels, notes:res.notes || ''})
        showPanel('query')
        return
      }
      if (!res.drafts || automatic) return
      setDrafts((prev) => mergeDrafts(prev, res.drafts ?? [], currency))
      showPanel('review')
    } catch (err) {
      setMessages(messages)
      setInput(text)
      if (controller.signal.aborted) {
        return
      }
      if (err instanceof ApiError && err.code === 'AI_NOT_CONFIGURED') {
        setError('尚未配置 AI。请管理员在 AI 设置中配置模型。')
      } else {
        setError(err instanceof Error ? err.message : String(err))
      }
    } finally {
      setBusy(false)
      abortRef.current = null
    }
  }

  const updateDraft = (key: string, patch: Partial<DraftItem>) => {
    task.current.focus = key
    setDrafts((prev) => prev.map((d) => (d.key === key ? { ...d, ...patch } : d)))
  }

  const updatePosting = (key: string, pi: number, patch: Partial<DraftPosting>) => {
    task.current.focus = key
    setDrafts((prev) =>
      prev.map((d) =>
        d.key === key
          ? { ...d, postings: d.postings.map((p, j) => (j === pi ? { ...p, ...patch } : p)) }
          : d,
      ),
    )
  }

  const toggleAll = () => {
    const allChecked = drafts.length > 0 && drafts.every((d) => d.checked)
    setDrafts((prev) => prev.map((d) => ({ ...d, checked: !allChecked })))
  }

  const selectedCount = drafts.filter((d) => d.checked).length

  const createSelected = async () => {
    const selected = drafts.filter((d) => d.checked)
    if (selected.length === 0 || busy || creating) return
    await saveTransactions(selected, false)
  }

  async function saveTransactions(selected: DraftItem[], auto: boolean) {
    setCreating(true)
    setError(null)
    setResult(null)
    const saved = new Set<string>()
    const failed: string[] = []
    for (const d of selected) {
      try {
        const rev = await request<{ revision: number }>('/ledgers/' + ledgerId + '/revision')
        await request('/ledgers/' + ledgerId + '/transactions', {
          method: 'POST',
          body: JSON.stringify(toTransaction(d, currency)),
          revision: rev.revision,
        })
        saved.add(d.key)
      } catch (err) {
        failed.push(
          d.date + ' ' + (d.narration || d.payee || '交易') + '：' + (err instanceof Error ? err.message : String(err)),
        )
      }
    }
    const created = saved.size
    if (auto) {
      const remaining = selected.filter(d => !saved.has(d.key))
      if (remaining.length) setDrafts(prev => [...prev, ...remaining])
      const content = '自动入账 ' + created + ' 笔。' + (failed.length
        ? failed.length + ' 笔未完成，切换到「需要确认」可检查。\n' + failed.join('\n') : '')
      setMessages(prev => [...prev, {role:'assistant',content}])
      if (created) onCreated(true)
    } else {
      setResult({ created, failed })
      if (created > 0) {
        historyStart.current = messages.length + 1
        setMessages(prev => [...prev, { role: 'assistant', content: '已入账 ' + created + ' 笔。' + (failed.length ? '未完成的交易已保留。' : '') }])
        if (saved.has(task.current.focus ?? "")) task.current.focus = undefined
        setDrafts(prev => prev.filter(d => !saved.has(d.key)))
        onCreated(created === drafts.length && !opening.rows.length)
      }
    }
    setCreating(false)
  }

  function reset() {
    if (busy || creating || ((drafts.length || opening.rows.length) && !window.confirm('清空当前对话、全部待确认内容？'))) return
    session.current++
    historyStart.current = 0
    task.current = {}
    reviewTask.current = {}
    setConversationId(null)
    setInput('')
    setQuery(null)
    opening.replace([])
    showPanel(false)
    setMessages([])
    setDrafts([])
    setResult(null)
    setError(null)
  }

  async function openConversation(id: string) {
    if (id === conversationId) return
    if (busy || creating) throw new Error('请等待当前操作完成')
    const detail = await request<ChatConversationDetail>(`/ledgers/${ledgerId}/ai/conversations/${id}`)
    session.current++
    abortRef.current?.abort()
    historyStart.current = 0
    task.current = {}
    reviewTask.current = {}
    setInput('')
    setQuery(null)
    opening.replace([])
    showPanel(false)
    setDrafts([])
    setResult(null)
    setError(null)
    setConversationId(detail.id)
    setMessages(detail.messages.map((m) => ({ role: m.role, content: m.content })))
  }

  function removeDraft(key: string) {
    if (task.current.focus === key) task.current.focus = undefined
    historyStart.current = messages.length
    setDrafts(prev => prev.filter(d => d.key !== key))
  }

  const receiptSaved = (content: string) => {
    setMessages(prev => [...prev, { role: 'assistant', content }])
    onCreated(false)
  }
  return { receiptSaved, automatic, changeStrategy, pending, opening, query, messages, drafts, input, setInput, send, stop: () => abortRef.current?.abort(), reset,
    conversationId, openConversation,
    busy, creating, error, result, selectedCount, toggleAll, createSelected, updateDraft,
    updatePosting, removeDraft, currency }
}

export type LedgerChat = ReturnType<typeof useLedgerChat>
