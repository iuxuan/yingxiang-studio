# 映想漫画：Render 持久免费 / 超低成本公网部署指南

本方案采用 **单容器同域托管（Go API + Vue `dist/`）+ 永久免费外部 PostgreSQL + 永久免费对象存储 + 火山方舟日预算硬熔断**，在不购买付费服务器、付费 Redis 和付费磁盘的前提下实现**开放注册**且**休眠重启不丢图、账单严格封顶**。

---

## 1. 架构与成本构成

| 组件 | 推荐服务 | 档位与持久化 | 月固定成本 |
| --- | --- | --- | --- |
| Web 服务（前端 SPA + Go API + 内置任务 Runner） | **Render Web Service**（Docker） | 免费档（512MB RAM / 0.1 CPU，15 分钟闲置休眠） | **¥0** |
| 关系数据库（账号、会话、项目、任务与配额锁） | **Neon**（或 Supabase） | 永久免费档（0.5 GB PG 16/17，避免 Render PG 30 天过期） | **¥0** |
| 图片持久化（角色参考照、场景道具锚定、分镜图） | **Cloudflare R2** | 永久免费档（10 GB 存储、百万级请求、**免出口流量费**） | **¥0** |
| Redis | **不部署** | 自动启用内置 `LocalRunner` + PostgreSQL 事务锁限额 | **¥0** |
| SMTP 邮件服务 | **不部署** | 纯用户名 + 密码开放注册，无邮箱依赖 | **¥0** |
| AI 生图与分镜规划 | **火山方舟 Ark** | 按量付费（Seedream 5.0 Flash 约 ¥0.12/张），由 `JOB_DAILY_BUDGET_FEN` 每日硬封顶 | 按实际调用（默认每天封顶 **¥3.00**） |

---

## 2. 三步准备外部免费依赖

### 2.1 创建 Neon 永久免费 PostgreSQL
1. 登录 Neon 创建项目（建议区域选与 Render Web Service 相同的美西 `Oregon` 或新加坡 `Singapore`），数据库名可为 `yingxiang`（或默认 `neondb`）。
2. 复制连接串（形如 `postgresql://user:pass@ep-xxx.aws.neon.tech/neondb?sslmode=require`）作为 `DATABASE_URL`。
   - 后端启动时当 `AUTO_MIGRATE=true` 会自动通过嵌入式迁移器幂等建表，无需手工安装或运行 `goose`。

### 2.2 创建 Cloudflare R2 免费存储桶
1. 在 Cloudflare 控制台 → **R2 Object Storage** 创建私有存储桶（如 `yingxiang-assets`，无需开启公开访问，图片统一经 Go 后端鉴权读取）。
2. 在 **Manage R2 API Tokens** 创建具有该桶 **Object Read & Write** 权限的 API 令牌，记录：
   - `S3_ENDPOINT`：`https://<你的AccountID>.r2.cloudflarestorage.com`（注意末尾不要带桶名）
   - `S3_BUCKET`：`yingxiang-assets`
   - `S3_ACCESS_KEY_ID` 与 `S3_SECRET_ACCESS_KEY`

### 2.3 准备火山方舟 API Key
1. 在火山方舟控制台「开通管理」中确认已开通图像模型 `doubao-seedream-5-0-flash-260915` 与文本分镜模型 `doubao-seed-2-1-lite-260915`（或替换为你自己的接入点 ID `ep-...`）。
2. 复制 API Key 作为 `ARK_API_KEY`（若只想免费演示流程，可将 `PANEL_GENERATION_MODE` 改为 `mock`，此时无需 `ARK_API_KEY`，费用为 0）。

---

## 3. 在 Render 一键部署

1. 将包含 `Dockerfile` 与 `render.yaml` 的分支合入 GitHub 仓库。
2. 在 Render 控制台点击 **New → Blueprint**（或新建 Docker Web Service），连接仓库。
3. 按提示填入 `render.yaml` 中标记为 `sync: false` 的私密环境变量：
   - `DATABASE_URL`
   - `S3_ENDPOINT`、`S3_BUCKET`、`S3_ACCESS_KEY_ID`、`S3_SECRET_ACCESS_KEY`
   - `ARK_API_KEY`
4. **域名与同源校验**：
   - 使用 Render 默认分配的 `https://<service>.onrender.com` 时，后端会自动读取 Render 注入的 `RENDER_EXTERNAL_URL` 完成同源 CSRF 校验，`PUBLIC_ORIGIN` 留空即可。
   - 若绑定了自定义域名（如 `https://comic.example.com`），请将 `PUBLIC_ORIGIN` 设为 `https://comic.example.com,https://<service>.onrender.com`。
5. 部署完成后访问 `https://<你的域名>/api/readyz`，确认返回：
   ```json
   {
     "status": "ready",
     "env": "production",
     "mode": "ark",
     "postgres": "ok",
     "queue": "local-fallback",
     "storage": "ok",
     "storageBackend": "s3",
     "arkBootUsed": 0,
     "arkBootLimit": 50
   }
   ```

---

## 4. 开放注册下的防刷与运维开关

- **每日总账单硬熔断**：`JOB_DAILY_BUDGET_FEN=300` 表示全站所有账号每天（UTC 日）合计最多消费 **300 分（¥3.00，约 25 张图）**，达到上限后新任务会在调火山方舟前被 PostgreSQL 事务锁直接以 `429 DAILY_BUDGET_EXCEEDED` 拦截，绝不超支。
- **单用户配额**：`JOB_DAILY_LIMIT_PER_USER=8`（每人每天最多生成 8 张，恰好完成 1 篇 8 格作品）、`JOB_MAX_ACTIVE_PER_USER=1`（每人同时运行 1 格，避免单人占满队列）。
- **紧急暂停注册**：若遇恶意批量注册，无需改代码，在 Render 环境变量将 `REGISTRATION_ENABLED` 设为 `false` 重启即可临时关闭新用户注册（已注册用户不受影响）。
