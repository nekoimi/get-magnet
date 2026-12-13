# Scrapio

单体 Go 采集服务，支持 JavDB 列表和单条详情采集、去重、检索、复制和 CSV / TXT 导出。管理员登录后可查看资料库和最近 100 次采集，停止当前任务，或按批次查看新增资料。仅采集有权访问的内容。

前端在 `web/`，使用 React、TypeScript、Vite、shadcn/ui（base-lyra）、Tailwind CSS v4 和 Remix Icon。正式构建由 Go 嵌入静态产物。运行时需要 PostgreSQL，采集还需要由 CloakBrowser-Manager 提供的远程 Chromium。

## 本地启动

准备 Go 1.26、Node.js 22.12+、pnpm 10 和一个 PostgreSQL 数据库。复制 `config/dev.yaml.example` 为 `config/dev.yaml`，填写数据库、JWT 密钥与可选浏览器配置。已有配置时优先检查目标库。首次创建管理员前，通过环境变量 `SCRAPIO_ADMIN_PASSWORD` 提供初始密码。已有账号沿用原密码。

```sh
pnpm --dir web install --frozen-lockfile
pnpm --dir web build
go run ./cmd
```

打开 http://localhost:8093 ，首次账号为 `admin`。生产使用 HTTPS。前端开发可另开终端执行 `pnpm --dir web dev`，Vite 会将 /api 请求代理到本机 8093。修改页面后需重新构建 web 和 Go 才会更新内嵌页面。

## 运行方式

- 页面使用已配置的浏览器 Profile，每批只开一个独立标签页。用户需要事先在远程浏览器登录。遇到人工确认、登录等页面时本次采集结束，处理后可重新发起。
- 默认手动采集，列表默认 3 页，最多 20 页。环境变量 `COLLECT_CRON` 可开启默认列表的定时采集，使用上海时间的五段 cron。已有任务时不重复启动。
- 以来源和编号、来源和路径去重，保留首条记录。优选链接排在首位。批量选择只作用于本页，未选择时导出所有匹配记录。
- 导出、查询和登录不依赖浏览器在线。没有下载调度、网盘、播放或 Python gRPC 依赖。

## 验证

```sh
go test ./...
go vet ./...
pnpm --dir web test
pnpm --dir web build
```

指定独立测试数据库 URL 到 `SCRAPIO_TEST_DSN` 会启用 PostgreSQL 集成测试。测试创建临时 schema，结束后移除。构建 web 后可另设 `CHECK_UI=1` 核对嵌入首页。测试使用离线页面样例，不连接第三方站点。

[部署、历史导入和回滚](docs/deployment.md)
