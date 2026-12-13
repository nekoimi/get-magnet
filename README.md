# Scrapio

单体 Go 采集服务，支持 JavDB 列表和单条详情采集、去重、检索、复制和 CSV / TXT 导出。管理员可配置多个采集任务、分类和执行周期，在执行记录中查看排队进度、停止任务或按批次查看新增资料。仅采集有权访问的内容。

前端在 `web/`，使用 React、TypeScript、Vite、shadcn/ui（base-lyra）、Tailwind CSS v4 和 Remix Icon。正式构建由 Go 嵌入静态产物。运行时需要 PostgreSQL，采集还需要由 CloakBrowser-Manager 提供的远程 Chromium。

## 本地启动

准备 Go 1.26、Node.js 22.12+、pnpm 10 和一个 PostgreSQL 数据库。复制 [配置示例](config/dev.yaml.example) 为 `config/dev.yaml`，填写数据库连接和 JWT 密钥。首次启动空库前设置环境变量 `SCRAPIO_ADMIN_PASSWORD`，已有账号沿用原密码。

```sh
pnpm --dir web install --frozen-lockfile
pnpm --dir web build
go run ./cmd
```

打开 [本地控制台](http://localhost:8093)，首次账号为 `admin`。前端开发可另开终端执行 `pnpm --dir web dev`，Vite 会将 `/api` 请求代理到本机 8093。修改页面后需重新构建 web 和 Go 才会更新内嵌页面。

## 管理后台

1. 在「分类管理」维护一级分类。预置「中文字幕」「无中文字幕」和系统分类「未分类」。分类只决定资料归属，实际采集范围由入口地址决定。
2. 在「采集任务」新建或复制任务，选择采集源、入口、分类和页数。JavDB 支持 `https://javdb.com/censored` 列表和 `/v/` 详情。列表默认 3 页，最多 20 页。详情固定 1 页。临时采集无需保存任务。
3. 开启定时后选择周期或输入五段 Cron，例如 `5 3,14 * * *`。统一使用上海时间，保存后立即生效。暂停定时保留周期，仍可立即执行。复制任务默认关闭定时。
4. 在「执行记录」查看当前进度、取消排队或停止正在执行的批次。配置在入队时保存快照，编辑任务只影响下次入队。同一任务有活跃批次时复用该批次，其他任务按入队顺序串行执行。服务重启后继续处理已排队批次，中断的批次需要手动重跑，停机期间的定时不会追补。
5. 在「资料库」按分类、来源、首次采集任务、日期和关键词筛选，支持批量移动分类。重复采集不会覆盖首次分类和链接。删除任务保留资料和执行记录。有任务或活跃批次引用的分类不能删除，删除非空分类需同时选择迁移目标。

## 演员管理

- 采集详情时自动建立演员档案并保留站点演员 ID、主页和原始姓名。沿用 JavDB 原有演员筛选范围。相同来源和站点 ID 复用同一档案，姓名允许重复。编辑显示名、别名和备注不会修改站点身份。
- 在「演员管理」按名称、别名或站点原名搜索，按资料数、最近新增、创建时间或名称排序。点击演员可查看各分类的资料数量及最近新增资料，点击数量进入资料库。
- 在资料库按演员精确筛选，或用关键词搜索显示名和别名。CSV 采用当前档案显示名及关联顺序。资料详情中的「调整演员」支持增删和排序。仅无关联资料的演员可以删除。
- 升级时 `003_actors.sql` 按来源与历史姓名拆分档案，保留原始文本。旧表导入也使用相同的关联逻辑。仅有姓名时为临时档案，同名可能暂时共用一个档案。
- 「补全身份」会按所选来源加入一次手动执行，逐条重读待补全的资料详情，检查编号、已有姓名和站点 ID。手动调整过关联的资料会跳过。身份缺失或有冲突时保留原关联，在执行记录中报告失败，可再次发起。补全不修改分类、采集批次、时间和链接。

## 升级已有单体版本

先停止旧服务，备份 PostgreSQL 和部署配置。启动新版时自动执行 `internal/store/migrations` 中未应用的 SQL，事务成功后记录版本。升级会创建默认手动任务，历史批次入口与原默认列表完全匹配的资料归入「中文字幕」，其余资料归入「未分类」。请在后台核对并按需移动。备用入口不自动创建任务。

旧版 `COLLECT_CRON` 或 `collect.cron` 仅在首次执行任务迁移时读取。若要继承原周期，首次升级时保留原配置和环境变量传递，升级完成后移除。后续以数据库中的任务配置为准。若需回滚，请停止服务并恢复升级前的数据库备份和旧构建，提前另存升级后新增的数据。

## 接入采集源

在 `internal/source/<站点>` 下实现 `source.Source`，在 `cmd/main.go` 的 `source.NewRegistry` 显式注册，重建应用。Key 用于任务配置，Name 沿用资料表中的来源标识，二者发布后应保持稳定。地址校验、页面就绪条件、列表翻页、详情解析、链接优选与去重路径均由站点提供。后台通过 `/api/sources` 获取选项，普通任务无须配置解析脚本。

## 运行方式

- 每批使用同一浏览器 Profile 的独立标签页。若你已在专用 Profile 中亲自确认符合 JavDB 的法定年龄及所在地访问要求，并授权重复确认，可设 `COLLECT_AUTO_CONFIRM_AGE=true`。手动和定时任务都会在已识别的年龄弹窗中点击一次站点的肯定按钮，等待页面恢复最多 30 秒。无法识别或未通过时，本次任务标记为需人工处理。
- 默认关闭自动确认。手动任务会保留当前标签页最多 3 分钟，在 CloakBrowser Manager 完成确认后自动继续。定时任务遇到年龄提示时直接报告需人工处理。登录、验证码等其他验证始终由本人处理，服务不保存站点账号密码。
- 支持简体中文、繁体中文和英文页面。访问时保留语言选择，资料去重忽略详情地址中的 `locale` 参数，标题保留首次采集时的原文。
- 以来源和编号、来源和路径去重，保留首条记录。优先按文件名标记筛选磁力链接，其次选高清链接。两组都没有有效磁力链接时按页面顺序保留普通磁力链接。批量选择只作用于本页，未选择时导出所有匹配记录。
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
| `COLLECT_AUTO_CONFIRM_AGE` | 对应 YAML 的 `collect.auto_confirm_age`，默认 `false`。仅用于已授权的专用 Profile |

[Compose 示例](docker-compose.example.yaml) 通过环境变量配置，使用根目录的 [Dockerfile](Dockerfile) 构建。镜像只运行 Scrapio，数据库与远程浏览器由外部提供。

```sh
docker compose -f docker-compose.example.yaml up -d --build
```

默认绑定本机 8093。生产环境通过 HTTPS 反向代理访问，检查 `/healthz` 和管理员登录。Manager 返回的 CDP WebSocket 地址需能从容器直连，浏览器空闲回收由 Manager 负责。

## 旧数据导入与回滚

新版复用管理员表，另建资料、分类、采集任务和执行记录表。启动时不会自动导入旧表，也不会修改旧下载状态。

1. 备份原数据库和配置，先在副本演练。正式切换前停用旧采集和下载调度。
2. 确认旧 `magnets` 表与 master 字段一致，`links` 为 JSON 字符串数组。无时区的时间按上海时间解释，带时区的时间保留原时刻。原部署使用其他时区时，先核对 [导入 SQL](internal/store/import.go) 和跨日记录。
3. 停用服务后，在目标库配置下运行 `go run ./cmd -import-legacy`。容器部署使用 `docker compose -f docker-compose.example.yaml run --rm scrapio -import-legacy`。命令按原 ID 顺序导入，可重复运行，已有记录不会被覆盖。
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

设置 `SCRAPIO_TEST_MANAGER` 和 `SCRAPIO_TEST_PROFILE` 后，运行 `go test -count=1 ./internal/source/javdb -run TestRenderedPrompts` 可以在专用的 Manager 测试 Profile 中验证提示框识别和 WebSocket 心跳。测试仅打开内联样例页面，结束后关闭测试标签页。
