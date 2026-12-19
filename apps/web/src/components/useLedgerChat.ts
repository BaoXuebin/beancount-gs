import { useEffect, useRef, useState } from 'react'
import { ApiError, request } from '@/api/client'
import type { AiRecordBatchResult, Posting, Transaction, TransactionCreate } from '@/api/types'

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

function postingSig(p: Posting | DraftPosting): string {
  const u = (p as Posting).units
  if (u) {
    return p.account + '|' + u.number + '|' + u.currency
  }
  const d = p as DraftPosting
  return d.account + '|' + d.number + '|' + d.currency
}

function signatureOf(t: Transaction | Omit<DraftItem, 'key' | 'checked'>): string {
  const postings = (t.postings ?? []).map(postingSig).join(';')
  return [t.date, t.payee ?? '', t.narration ?? '', postings].join('::')
}

// 弱匹配键：忽略金额 / 币种，AI 只改金额或币种时仍能对上同一草稿，保留勾选状态。
function weakKeyOf(t: Transaction | Omit<DraftItem, 'key' | 'checked'>): string {
  const accounts = (t.postings ?? []).map((p) => p.account).join(';')
  return [t.date, t.payee ?? '', t.narration ?? '', accounts].join('::')
}

function mergeDrafts(prev: DraftItem[], txns: Transaction[], currency: string): DraftItem[] {
  const prevBySig = new Map<string, DraftItem>()
  const prevByWeak = new Map<string, DraftItem>()
  for (const d of prev) {
    prevBySig.set(signatureOf(d), d)
    prevByWeak.set(weakKeyOf(d), d)
  }
  const out: DraftItem[] = []
  const used = new Set<string>()
  for (const t of txns) {
    const sig = signatureOf(t)
    const weak = weakKeyOf(t)
    const match = prevBySig.get(sig) ?? prevByWeak.get(weak)
    const old = match && !used.has(match.key) ? match : undefined
    if (old) used.add(old.key)
    const base = toDraftItem(t, currency)
    out.push({
      ...base,
      key: old?.key ?? (crypto.randomUUID ? crypto.randomUUID() : String(Math.random())),
      checked: old ? old.checked : true,
    })
  }
  return out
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

export function useLedgerChat(ledgerId: string, currency: string, showDrafts: () => void, onCreated: (done: boolean) => void) {
  const [messages, setMessages] = useState<ChatMsg[]>([])
  const [drafts, setDrafts] = useState<DraftItem[]>([])
  const [input, setInput] = useState('')
  const [busy, setBusy] = useState(false)
  const [creating, setCreating] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [result, setResult] = useState<{ created: number; failed: string[] } | null>(null)

  const chatUrl = '/ledgers/' + ledgerId + '/ai/record/chat'
  const abortRef = useRef<AbortController | null>(null)

  useEffect(() => () => abortRef.current?.abort(), [])
  const historyStart = useRef(0)

  const send = async () => {
    const text = input.trim()
    if (!text || busy || creating) return
    const nextMessages = [...messages, { role: 'user' as const, content: text }]
    setMessages(nextMessages)
    setInput('')
    setBusy(true)
    setError(null)
    setResult(null)
    const controller = new AbortController()
    abortRef.current = controller
    try {
      const res = await request<AiRecordBatchResult>(chatUrl, {
        method: 'POST',
        body: JSON.stringify({
          messages: nextMessages.slice(historyStart.current).slice(-12),
          drafts: drafts.map(d => toTransaction(d, currency)),
        }),
        signal: controller.signal,
      })
      setMessages((prev) => [...prev, { role: 'assistant', content: res.notes || '草稿已更新，请核对后确认入账。' }])
      setDrafts((prev) => mergeDrafts(prev, res.drafts ?? [], currency))
      showDrafts()
    } catch (err) {
      setMessages(messages)
      setInput(text)
      if (controller.signal.aborted) {
        return
      }
      if (err instanceof ApiError && err.code === 'AI_NOT_CONFIGURED') {
        setError('尚未配置 AI。请在服务端 config.yaml 配置模型并重启服务，或先使用手动记账。')
      } else {
        setError(err instanceof Error ? err.message : String(err))
      }
    } finally {
      setBusy(false)
      abortRef.current = null
    }
  }

  const updateDraft = (key: string, patch: Partial<DraftItem>) => {
    setDrafts((prev) => prev.map((d) => (d.key === key ? { ...d, ...patch } : d)))
  }

  const updatePosting = (key: string, pi: number, patch: Partial<DraftPosting>) => {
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
    setResult({ created, failed })
    if (created > 0) {
      historyStart.current = messages.length + 1
      setMessages(prev => [...prev, { role: 'assistant', content: '已入账 ' + created + ' 笔。' + (failed.length ? '未成功的草稿已保留。' : '') }])
      setDrafts(prev => prev.filter(d => !saved.has(d.key)))
      onCreated(created === drafts.length)
    }
    setCreating(false)
  }

  function reset() {
    if (busy || creating || (drafts.length && !window.confirm('清空当前对话和未入账草稿？'))) return
    historyStart.current = 0
    setInput('')
    setMessages([])
    setDrafts([])
    setResult(null)
    setError(null)
  }

  function removeDraft(key: string) {
    historyStart.current = messages.length
    setDrafts(prev => prev.filter(d => d.key !== key))
  }

  return { messages, drafts, input, setInput, send, stop: () => abortRef.current?.abort(), reset,
    busy, creating, error, result, selectedCount, toggleAll, createSelected, updateDraft,
    updatePosting, removeDraft, currency }
}

export type LedgerChat = ReturnType<typeof useLedgerChat>
