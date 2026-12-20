import { buttonVariants } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'

export function ExportPage() {
  return (
    <div>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold">导出与备份</h1>
          <p className="mt-1 text-sm text-muted-foreground">数据可随时带走，账本文件即资产</p>
        </div>
      </div>

      <div className="mt-6 grid gap-4 sm:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="text-base">导出账本文件</CardTitle>
            <CardDescription>打包 index.bean / month / account / price / event 为 zip</CardDescription>
          </CardHeader>
          <CardContent>
            <button
              type="button"
              className={buttonVariants()}
              onClick={() => window.alert('导出接口尚未实现（计划中），可先通过「源文件」逐文件查看或下载')}
            >
              立即导出
            </button>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle className="text-base">导出元数据</CardTitle>
            <CardDescription>币种配置（JSON）</CardDescription>
          </CardHeader>
          <CardContent>
            <button
              type="button"
              className={buttonVariants({ variant: 'outline' })}
              onClick={() => window.alert('元数据导出接口尚未实现（计划中）')}
            >
              导出元数据
            </button>
          </CardContent>
        </Card>
      </div>

      <Card className="mt-4">
        <CardHeader>
          <CardTitle className="text-base">备份历史</CardTitle>
          <CardDescription>写前快照自动提交到账本 Git 仓库；SQLite 元数据使用独立快照</CardDescription>
        </CardHeader>
        <CardContent className="text-sm text-muted-foreground">
          写前快照在编辑前自动生成，Git 仓库自动去重压缩；旧版 bak/ 快照不再新增。
        </CardContent>
      </Card>
    </div>
  )
}
