# Go 依赖准备

当前包含 go.mod/go.sum 和 cmd/envcheck 环境自检，安装 Gin、pgx、Asynq 和 Redis 客户端。尚未创建 HTTP 服务或漫画业务。

envcheck 会导入并真实检查这些库，因此运行 go mod tidy 后保留为直接依赖。它连接本地 PostgreSQL、两个 Redis，并执行一条独立的 Asynq 自检任务，不创建漫画或业务表。

在本目录执行 go mod download 可恢复依赖缓存，go mod verify 可校验缓存。工具链和具体依赖版本见 go.mod，校验信息见 go.sum。

从本目录运行自检：

```sh
set -a
source ../.env.local
set +a
go run ./cmd/envcheck
```

先在项目根目录启动 compose.dev.yaml 中的容器。上面的环境变量只对当前终端生效，不会上传密码。
