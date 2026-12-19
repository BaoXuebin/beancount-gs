import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Plus } from 'lucide-react'
import { buttonVariants } from '@/components/ui/button'
import { TransactionEditDialog } from '@/components/TransactionEditDialog'
import { TemplatesDialog } from '@/components/TemplatesDialog'
import type { TransactionTemplate } from '@/api/types'

export function RecordActions({ ledgerId, onSaved }: { ledgerId: string; onSaved: () => void }) {
  const [templatesOpen, setTemplatesOpen] = useState(false)
  const [createOpen, setCreateOpen] = useState(false)
  const [createInitial, setCreateInitial] = useState<TransactionTemplate | null>(null)

  return (
    <>
      <div className="flex flex-wrap items-center gap-1">
        <Link to={`/ledgers/${ledgerId}/import`} className={buttonVariants({ variant: 'ghost', size: 'sm' })}>
          导入
        </Link>
        <button
          type="button"
          className={buttonVariants({ variant: 'ghost', size: 'sm' })}
          onClick={() => setTemplatesOpen(true)}
        >
          模板
        </button>
        <button
          type="button"
          className={buttonVariants({ size: 'sm' })}
          onClick={() => {
            setCreateInitial(null)
            setCreateOpen(true)
          }}
        >
          <Plus /> 手动记账
        </button>
      </div>
      <TemplatesDialog
        open={templatesOpen}
        onOpenChange={setTemplatesOpen}
        ledgerId={ledgerId}
        onUse={(template) => {
          setCreateInitial(template)
          setCreateOpen(true)
        }}
      />

      <TransactionEditDialog
        open={createOpen}
        onOpenChange={(open) => !open && setCreateOpen(false)}
        ledgerId={ledgerId}
        initial={createInitial}
        onSaved={() => {
          setCreateOpen(false)
          setCreateInitial(null)
          onSaved()
        }}
      />

    </>
  )
}
