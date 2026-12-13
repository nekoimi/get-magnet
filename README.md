# Scrapio

单体 Go 采集服务，支持 JavDB 列表和单条详情采集、去重、检索、复制和 CSV / TXT 导出。管理员登录后可查看资料库和最近 100 次采集，停止当前任务，或按批次查看新增资料。仅采集有权访问的内容。

前端在 `web/`，使用 React、TypeScript、Vite、shadcn/ui（base-lyra）、Tailwind CSS v4 和 Remix Icon。正式构建由 Go 嵌入静态产物。运行时需要 PostgreSQL，采集还需要由 CloakBrowser-Manager 提供的远程 Chromium。

## 本地启动

准备 Go 1.26、Node.js 22.12+、pnpm 10 和一个 PostgreSQL 数据库。复制 [配置示例](config/dev.yaml.example) 为 `config/dev.yaml`，填写数据库连接和 JWT 密钥。首次启动空库前设置环境变量 `SCRAPIO_ADMIN_PASSWORD`，已有账号沿用原密码。

```sh
pnpm --dir web install --frozen-lockfile
pnpm --dir web build
go run ./cmd
```

打开 [本地控制台](http://localhost:8093)，首次账号为 `admin`。前端开发可另开终端执行 `pnpm --dir web dev`，Vite 会将 `/api` 请求代理到本机 8093。修改页面后需重新构建 web 和 Go 才会更新内嵌页面。

## 运行方式

- 页面使用已配置的浏览器 Profile，每批只开一个独立标签页。用户需要事先在远程浏览器登录。遇到人工确认、登录等页面时本次采集结束，处理后可重新发起。
- 默认手动采集，列表默认 3 页，最多 20 页。环境变量 `COLLECT_CRON` 可开启默认列表的定时采集，使用上海时间的五段 cron。已有任务时不重复启动。
- 以来源和编号、来源和路径去重，保留首条记录。优选链接排在首位。批量选择只作用于本页，未选择时导出所有匹配记录。
- 登录、查询和导出不依赖浏览器在线。CSV 包含全部候选链接，TXT 每行一条优选链接。

## 配置与部署

环境变量优先于 YAML。默认读取 `config/dev.yaml`，设置 `APP_ENV=prod` 后读取 `config/prod.yaml`，也可用 `CONFIG_FILE` 指定文件。各环境共用同一份示例。

| 环境变量 | 用途 |
| --- | --- |
| `DB_DSN` | PostgreSQL 连接串，首次启动需要建表权限 |
| `JWT_SECRET` | 独立随机签名密钥 |
| `SCRAPIO_ADMIN_PASSWORD` | 初始化管理员的密码，创建后可移除 |
| `PORT` | HTTP 端口，默认 8093 |
| `CLOAK_MANAGER_URL`、`CLOAK_PROFILE_ID` | 采集用的 Manager 基地址和专用 Profile |
| `CLOAK_AUTH_TOKEN` | 可选的 Manager API 令牌 |
| `COLLECT_CRON` | 留空关闭定时采集，例如 `5 3,14 * * *` |

[Compose 示例](docker-compose.example.yaml) 通过环境变量配置，使用根目录的 [Dockerfile](Dockerfile) 构建。镜像只运行 Scrapio，数据库与远程浏览器由外部提供。

```sh
docker compose -f docker-compose.example.yaml up -d --build
```

默认绑定本机 8093。生产环境通过 HTTPS 反向代理访问，检查 `/healthz` 和管理员登录。Manager 返回的 CDP WebSocket 地址需能从容器直连，浏览器空闲回收由 Manager 负责。

## 旧数据导入与回滚

新版复用管理员表，另建 `items` 和 `collection_runs`。启动时不会自动导入旧表，也不会修改旧下载状态。

1. 备份原数据库和配置，先在副本演练。正式切换前停用旧采集和下载调度。
2. 确认旧 `magnets` 表与 master 字段一致，`links` 为 JSON 字符串数组。无时区的时间按上海时间解释，带时区的时间保留原时刻。原部署使用其他时区时，先核对 [导入 SQL](internal/store/import.go) 和跨日记录。
3. 在目标库配置下运行 `go run ./cmd -import-legacy`。容器部署使用 `docker compose -f docker-compose.example.yaml run --rm scrapio -import-legacy`。命令按原 ID 顺序导入，可重复运行，已有记录不会被覆盖。
4. 核对新增、重复和待核对数量，按旧 ID 检查异常，抽查时间和优选链接。使用专用 Profile 试采一页，验证重复采集、人工确认、停止和标签页回收。
5. 回滚前导出新增资料，停止新版，保留新表并恢复原构建与配置。新数据不会回写到旧表。如需禁用下载，保持旧调度关闭。

## 验证

```sh
go test ./...
go vet ./...
pnpm --dir web test
pnpm --dir web build
```

指定独立测试数据库 URL 到 `SCRAPIO_TEST_DSN` 会启用 PostgreSQL 集成测试。测试创建临时 schema，结束后移除。构建 web 后可另设 `CHECK_UI=1` 核对嵌入首页。测试使用离线页面样例，不连接第三方站点。
