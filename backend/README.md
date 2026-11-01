# 本地 Go 服务

当前包含账号 HTTP API 与开发环境自检；漫画项目保存、生成业务和云端身份接入仍待后续任务。

## 启动账号服务

在项目根目录先启动开发 Compose，再从 backend 目录执行：

```sh
set -a
source ../.env.local
set +a
go run ./cmd/migrate
go run ./cmd/api
```

迁移通过已安装的 goose 执行，数据库连接从环境读取，不把密码拼进命令参数或日志。API 仅监听 127.0.0.1:8081，前端同源代理到该地址。APP_ENV 仅允许 development/test；不作为公网登录实现直接部署。停止服务使用 Ctrl+C，数据库数据会保留。

## 接口

| 请求 | 行为 |
| --- | --- |
| GET /api/health | 本地服务状态 |
| GET /api/auth/session | 当前用户及 CSRF token；必要时建立匿名会话 |
| GET /api/auth/me | 当前已登录用户，未登录返回 401 |
| POST /api/auth/register | 创建本地账号并登录 |
| POST /api/auth/login | 密码校验成功后轮换会话 |
| POST /api/auth/logout | 撤销旧会话，返回新匿名会话 |

写接口要求 JSON、匹配的 Origin 与 X-XSRF-TOKEN。注册/登录 body 为 username、password；退出为 {}。密码使用 x/crypto/bcrypt，成本 12；账号和会话状态保存在 PG。Cookie 为 HttpOnly / SameSite=Strict，绝对有效期 8 小时；会话 ID 的 SHA-256 校验值存入数据库，登录和退出时原子轮换。开发服务经明文 loopback HTTP 连接，Cookie 不设置 Secure；公网仍需 OIDC、HTTPS 和部署层防护。

## 验证

```sh
go mod verify
go test -race ./...
go vet ./...
go run ./cmd/envcheck
```

带 POSTGRES_PASSWORD 时，账号集成测试在随机临时 schema 中测试真实 PG，结束后只删除该测试 schema。不带环境变量时会明确 skip PG 集成测试，不能将 skip 称为数据库通过。envcheck 另行连接 PG/双 Redis 并执行 Asynq 探针。
