# get-magnet 项目上下文

get-magnet 是一个 Go 1.26 采集服务，模块路径沿用 `github.com/nekoimi/get-magnet`。首版提供 JavDB 采集、去重、查询、复制和导出。运行期依赖 PostgreSQL，采集按需连接 CloakBrowser-Manager 提供的远程 Chromium。

## 目录与运行方式

- `cmd/main.go` 显式初始化配置、数据库、采集器、定时任务和 HTTP 服务。手动和定时采集共用 PostgreSQL 队列和单个 Runner。
- `internal/config` 使用 Viper 读取环境变量与 YAML。示例在 `config/dev.yaml.example`。默认端口为 8093。
- `internal/api` 与 `internal/server` 包含管理员认证、JWT 中间件、gorilla/mux 路由及导出。
- `internal/browser` 用 chromedp 打开单批任务的独立标签页，通过 Manager 按需启动专用 Profile，空闲 15 分钟后自动停止。该 Profile 由应用独占管理，关闭时保留持久化资料。
- `internal/collect` 负责动态 Cron、入队、串行执行、取消和进度。
- `internal/profile` 读取 AVBase 和日文维基百科的公开演员资料，按来源与外部 ID 隔离身份。`profile_sync` 使用同一队列，档案绑定和字段锁由 `internal/store/profile_sources.go` 处理，独立于影片采集站点身份。
- `internal/source` 定义采集源接口，站点校验、浏览器页面规则、解析和身份路径放在独立子包。`internal/model` 存放共享类型。
- `internal/db` 保留 xorm 管理员表。资料与采集记录使用同一 PostgreSQL 连接池，建表 SQL 见 `internal/store/migrations/`。
- `internal/store/actors.go` 管理演员档案，`item_actors.go` 负责资料关联和历史补全。资料检索和 CSV 导出共用关联表，`items.actors` 仅保存原始文本。`item_sources` 和 `item_links` 记录全局编号下的来源与链接，`item_source_actors` 保留原始出演证据。
- `internal/store/matching.go` 与 `match.sql` 负责候选匹配。站点身份和演员关联保留在原档案，业务查询通过 `visible_sources`、`visible_credits` 读取合并后的结果。新来源只有在能确认原始出演列表完整时才能标记 `CompleteCast`。
- `internal/legacy/` 负责只读预检、JavDB 双库导入及迁移核对。详见 [旧数据导入与回滚](docs/guide.md#旧数据导入与回滚)。
- `web/` 是仓库内的 React、TypeScript、Vite 项目，使用 shadcn/ui、Tailwind CSS v4 和 Remix Icon。生产资源由 Go 嵌入。

## 构建与测试

```sh
pnpm --dir web install --frozen-lockfile
pnpm --dir web test
pnpm --dir web build
go test ./...
go vet ./...
go build -o output/get-magnet ./cmd
```

`go run ./cmd` 启动应用。`pnpm --dir web dev` 提供前端热更新，并将 API 代理给本机 8093。前端构建后需要重新编译 Go 才能更新嵌入资源。

`GET_MAGNET_TEST_DSN` 指向独立 PostgreSQL 测试库时启用集成测试，可另设 `CHECK_UI=1` 检查已构建的内嵌首页。具体配置见 [使用指南](docs/guide.md#验证)。
