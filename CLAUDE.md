# Scrapio 开发说明

项目结构和命令见 [AGENTS.md](AGENTS.md)，配置与本地启动见 [README.md](README.md)，旧数据导入与回滚见 [部署说明](docs/deployment.md)。

## 常用命令

```sh
pnpm --dir web install --frozen-lockfile
pnpm --dir web dev
pnpm --dir web test
pnpm --dir web build
go mod download
go test ./...
go test ./internal/collect -run TestDetail -v
go vet ./...
go run ./cmd
```

## 架构概览

`cmd/main.go` 启动单个 Go 应用。采集由 `internal/collect` 和 `internal/browser` 实现，存储与历史导入集中在 `internal/store`。管理员认证沿用 PostgreSQL、xorm 和 JWT。HTTP 路由位于 `internal/server/router.go`。

`web/` 使用 React、TypeScript、Vite、shadcn/ui、Tailwind CSS v4 和 Remix Icon。前端构建产物由 `web/embed.go` 打包进 Go 应用。
