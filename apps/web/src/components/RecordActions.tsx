import { useState } from 'react'
import { Plus } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { TransactionEditDialog } from '@/components/TransactionEditDialog'

export function RecordActions({ ledgerId, onSaved }: { ledgerId: string; onSaved: () => void }) {
  const [open, setOpen] = useState(false)
  return <>
    <Button size="sm" onClick={() => setOpen(true)}><Plus /> 手动记账</Button>
    <TransactionEditDialog open={open} onOpenChange={setOpen} ledgerId={ledgerId} onSaved={onSaved} />
  </>
}
