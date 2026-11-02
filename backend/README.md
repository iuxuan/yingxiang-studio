# 本地 Go 服务

当前包含账号 API、T03 漫画项目持久化 API 与开发环境自检；生成业务和公网身份接入仍待后续任务。

## 启动开发服务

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

## T03 漫画项目接口

所有请求除会话 Cookie 外携带 `X-Account-ID`（前端正在编辑的账号 ID）。它必须匹配服务端会话，仅作身份切换检查；归属查询仍以服务端账号为准。POST/PUT 同样要求 Origin、JSON 与 X-XSRF-TOKEN。

| 请求 | 行为 |
| --- | --- |
| GET /api/projects?cursor=… | 当前账号的项目，50 条一页，返回 projects/nextCursor |
| POST /api/projects | 创建完整八格 Draft；Idempotency-Key 必须等于 draft.id |
| GET /api/projects/:id | 返回完整 Draft，非本人或不存在返回 404 |
| PUT /api/projects/:id/draft | 提交完整 Draft，version 为预期项目修订；冲突 409 |

完整协议见 [T03 OpenAPI](../docs/contracts/t03-projects.openapi.json)。这是当前开发聚合接口，尚未实现长期设计中的逐格修订和任务 API。漫画限 2 角色、8 格，每格最多 8 条对白，body 上限 1 MiB。严格拒绝未知/缺失/null 必填字段、非法枚举、重复 ID 和跨格角色引用。标题不能为空；字符串长度按 JS UTF-16 计数，与前端保持一致。

PG 分别保存项目、角色和分镜，JSONB 保存子对象的可变设定和对白；按项目事务更新，CAS 校验 owner/id/version 后才替换子表。读事务使用 Repeatable Read。一条子表失败即全笔回滚。创建请求使用 UUID 与请求哈希做幂等，修改版内容不能借重试覆盖旧项目。

## 验证

```sh
go mod verify
go test -race ./...
go vet ./...
go run ./cmd/envcheck
```

带 POSTGRES_PASSWORD 时，账号集成测试在随机临时 schema 中测试真实 PG，结束后只删除该测试 schema。不带环境变量时会明确 skip PG 集成测试，不能将 skip 称为数据库通过。envcheck 另行连接 PG/双 Redis 并执行 Asynq 探针。
