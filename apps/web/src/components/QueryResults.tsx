import type { QueryPanel } from './useLedgerChat'

const labels: Record<string,string> = {
  allocation: '直线法折旧计划', query_accounts: '账户余额', query_transactions: '交易流水',
  total: '收支汇总', trend: '变化趋势', payee: '按商家统计',
  Income: '收入', Expenses: '支出', Assets: '资产变动', Liabilities: '负债变动', Equity: '权益变动',
}
const amount = (n:number) => n.toLocaleString('zh-CN',{minimumFractionDigits:2,maximumFractionDigits:4})

function Results({ panel, currency }: { panel:QueryPanel; currency:string }) {
  const {tool, args, rows, total} = panel
  const kind = tool === 'query_stats' ? args?.kind || tool : tool
  const stats = tool === 'query_stats'
  const values = Object.fromEntries(rows)
  const summary = kind === 'total' && !args?.account && rows.length > 0
  const income = -Number(values.Income || 0)
  const expenses = Number(values.Expenses || 0)
  const maximum = Math.max(1,...rows.map(row => Math.abs(Number(row[1])) || 0))
  const headers = tool === 'allocation' ? ['期末日期','本期折旧','累计折旧','期末净值'] : stats ? [kind === 'trend' ? '时间' : kind === 'payee' ? '商家' : '科目', currency] :
    tool === 'query_accounts' ? ['账户','状态','市值 · ' + currency] : ['日期','交易','分录']
  return <section className="min-w-0 overflow-hidden rounded-xl border bg-card">
    <header className="flex flex-wrap items-center gap-2 border-b px-4 py-3 text-sm">
      <strong>{labels[kind]}</strong>
      <span className="text-xs text-muted-foreground">{Object.entries(args || {}).filter(([key])=>key !== 'kind').map(([,value])=>value).join(' · ')}</span>
      <code className="ml-auto text-xs text-primary">{tool === 'allocation' ? '直线法 · 按月' : 'MCP · ' + tool}</code>
    </header>
    {summary && <div className="grid grid-cols-3 gap-2 border-b bg-accent/50 p-3">
      {[['收入',income],['支出',expenses],['结余',income-expenses]].map(([label,value])=>
        <div key={label} className="min-w-0 text-xs text-muted-foreground">{label}
          <div className="mt-1 break-all text-sm font-semibold tabular-nums text-foreground lg:text-base">{amount(Number(value))}</div>
        </div>)}
    </div>}
    {!total ? <p className="p-5 text-sm text-muted-foreground">没有匹配的数据</p> :
      <div className="overflow-x-auto"><table className="w-full text-left text-xs tabular-nums">
        <thead className="text-muted-foreground"><tr>{headers.map(h=><th key={h} className="px-3 py-2 font-normal last:text-right">{h}</th>)}</tr></thead>
        <tbody>{rows.map((row,i)=>{
          const n = Number(row[1]) * (row[0] === 'Income' || args?.account?.startsWith('Income') ? -1 : 1)
          return <tr key={i} className="border-t">
            {row.map((cell,j)=><td key={j} className="relative whitespace-pre-line px-3 py-2 first:whitespace-nowrap last:text-right">
              {stats && j===1 && <div className="absolute inset-y-1 right-0 rounded-l bg-primary/10" style={{width:Math.abs(n)/maximum*100+'%'}} />}
              {stats && j===1 ? amount(n) : kind==='total' ? labels[cell] || cell : cell}
            </td>)}
          </tr>
        })}</tbody>
      </table></div>}
    {total>rows.length && <p className="border-t p-3 text-xs text-muted-foreground">显示前 {rows.length} 行，共 {total} 行。可继续缩小查询范围。</p>}
  </section>
}

export function QueryResults({question,notes,panels,currency}:{question:string; notes:string; panels:QueryPanel[]; currency:string}) {
  return <div className="space-y-3">
    <h1 className="break-words text-base font-semibold">{question}</h1>
    <p className="whitespace-pre-wrap break-words text-sm leading-relaxed">{notes}</p>
    <div className={'grid items-start gap-3 ' + (panels.length>1 && panels.every(p=>p.tool==='query_stats') ? 'xl:grid-cols-2' : '')}>
      {panels.map((panel,i)=><Results key={i} panel={panel} currency={currency}/>)}
    </div>
  </div>
}
