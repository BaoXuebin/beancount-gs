import { Link } from 'react-router-dom'

export function Brand() {
  return (
    <Link to="/ledgers" aria-label="Beanly 豆记 · 账本列表" className="flex shrink-0 items-center gap-2">
      <img src="/beanly.svg" alt="" width="32" height="32" />
      <span className="hidden text-xl font-semibold tracking-[-0.045em] sm:inline">Beanly</span>
      <span className="hidden text-sm font-medium tracking-widest text-primary md:inline">豆记</span>
    </Link>
  )
}
