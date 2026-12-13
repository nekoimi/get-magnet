# Scrapio 部署与迁移

## 配置

优先读取环境变量。配置文件由 `CONFIG_FILE` 指定，默认尝试 `config/${APP_ENV}.yaml`，未指定环境时为 dev。示例见 `config/prod.yaml.example`。Docker 镜像不打包本地配置。

| 环境变量 | 说明 |
| --- | --- |
| DB_DSN | 已创建的 PostgreSQL 数据库，首次启动需要建表权限 |
| JWT_SECRET | 管理员 JWT 签名密钥，使用独立随机值 |
| SCRAPIO_ADMIN_PASSWORD | 首次初始化空管理员表时设置，完成后可以移除 |
| PORT | HTTP 端口，默认 8093 |
| CLOAK_MANAGER_URL / CLOAK_PROFILE_ID | Manager 基地址和已准备的专用 Profile |
| CLOAK_AUTH_TOKEN | Manager HTTP API 的可选 Bearer 令牌 |
| COLLECT_CRON | 默认关闭。示例 `5 3,14 * * *` |

```sh
docker compose -f docker-compose.example.yaml up -d --build
```

构建阶段将 web/dist 编译进 Go，最终仅运行 Scrapio。示例绑定本机 8093。通过 HTTPS 反向代理访问，检查 `/healthz` 和管理员登录。Manager 须返回可直连的 CDP WebSocket 地址，使用 HTTPS 时要保证代理证书受信任。远程浏览器的空闲回收由外部管理器负责。

## 从 master 的旧表导入

不带时区的旧时间按原容器的上海时间解释，带时区的时间保留原时刻。若原部署使用其他时区，请先在副本上调整导入 SQL 中的时区，并核对跨日记录。

1. 备份数据库和原部署配置，在副本上先试运行。确认原后台的下载和采集调度已经停用，尤其注意旧配置可能默认开启下载。新旧程序不能同时管理同一批任务。
2. 沿用管理员表。新版单独建立 `items`、`collection_runs`。启动时不会自动导入旧表。旧版 `magnets` 使用 master 字段和 JSON 字符串数组格式的 links。
3. 在相同数据库配置下运行 `go run ./cmd -import-legacy`，或用 `docker compose -f docker-compose.example.yaml run --rm scrapio -import-legacy`。命令按原 ID 读取，保留创建时间、优选链接和候选链接，打印新增、重复和待核对统计。遇到无效数据或编号与路径冲突，按输出的旧 ID 检查。可以重复执行，已有条目不会更新。
4. 核对导入总数与抽样时间、编号、链接。切换入口前用专用 Profile 试采一页，检查手动确认提示、重复采集、停止和标签页回收。确认没有调用旧下载器。
5. 回滚时先停止新版，保留新表和导出，再恢复原构建。若不希望重新启动下载，保持旧调度关闭。新版新增数据不会自动回写到旧表。
