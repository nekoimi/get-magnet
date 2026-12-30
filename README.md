# get-magnet

get-magnet 是一个自托管的 JavDB 资料库。支持手动或定时采集，按影片编号去重，可按演员、系列和分类检索，复制磁力或 ED2K 链接，也可导出 CSV / TXT。

## 快速启动

准备一个容器可访问的 PostgreSQL 数据库。需要采集时，请在启动前设置 `CLOAK_MANAGER_URL` 和 `CLOAK_PROFILE_ID`，连接 CloakBrowser Manager。

复制 [.env.example](.env.example) 为 `.env`，填写 `DB_DSN`、`JWT_SECRET` 和首次登录密码 `GET_MAGNET_ADMIN_PASSWORD`。生产环境建议固定[已发布的镜像版本](docs/guide.md#生产部署)。从三表旧库迁移时，请先按[迁移指南](docs/guide.md#旧数据导入与回滚)导入，再启动服务。

```sh
docker compose -f docker-compose.example.yaml up -d --wait
```

打开 [管理控制台](http://localhost:8093)，使用 `admin` 和首次设置的密码登录。

[使用指南](docs/guide.md) · [设计与原型](docs/design/README.md) · [本地开发](docs/guide.md#本地开发) · [配置说明](docs/guide.md#环境变量) · [升级与迁移](docs/guide.md#升级已有单体版本)
