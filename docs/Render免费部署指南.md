# 映想漫画：Render 持久免费部署与持续迭代指南

当前线上地址：<https://yingxiang-studio.onrender.com/>

本方案采用 **单容器同域托管（Go API + Vue `dist/`）+ Neon 永久免费 PostgreSQL + Backblaze B2 / Cloudflare R2 永久免费 10GB 对象存储 + 火山方舟日预算硬熔断**，在不购买付费服务器、付费 Redis 和付费磁盘的前提下实现**休眠重启不丢图、默认关闭陌生人注册（个人/受控创作空间）、账单严格封顶**。

---

## 1. 当前线上架构与成本构成

| 组件 | 当前服务 | 档位与持久化 | 月固定成本 |
| --- | --- | --- | --- |
| Web 服务（前端 SPA + Go API + 内置任务 Runner） | **Render Web Service**（Docker） | 免费档（512MB RAM / 0.1 CPU，15 分钟闲置休眠，唤醒约 50s） | **¥0** |
| 关系数据库（账号、会话、项目、任务与配额锁） | **Neon PostgreSQL** | 永久免费档（不存图片二进制，仅存结构化元数据，长期够用） | **¥0** |
| 图片持久化（角色参考照、场景道具锚定、分镜图） | **Backblaze B2**（亦兼容 Cloudflare R2） | 前 10 GB 存储永久免费，S3 SigV4 协议直连 | **¥0** |
| Redis / SMTP | **不部署** | 自动启用内置 `LocalRunner` + PostgreSQL 事务锁限额 | **¥0** |
| AI 生图与分镜规划 | **火山方舟 Ark** | 按量付费（Seedream 5.0 Flash 约 ¥0.12/张），`REGISTRATION_ENABLED=false` 关闭公开注册 + `JOB_DAILY_BUDGET_FEN` 硬封顶 | 按实际调用付费 |

---

## 2. S3 对象存储配置要点（Backblaze B2 / Cloudflare R2）

后端使用零依赖标准 AWS Signature V4，支持任意 S3 兼容存储：

- **Backblaze B2**：
  - `S3_ENDPOINT`：`https://s3.<region>.backblazeb2.com`（例如 `https://s3.us-west-004.backblazeb2.com`，末尾不要带桶名）
  - `S3_REGION`：填桶所在的区域（如 `us-west-004`；即使留空或填 `auto`，后端也会从 `s3.<region>.backblazeb2.com` 自动识别）
  - `S3_BUCKET`：私有桶名称
  - `S3_ACCESS_KEY_ID` / `S3_SECRET_ACCESS_KEY`：该桶专属 Application Key 的 `keyID` 与 `applicationKey`
- **Cloudflare R2**：
  - `S3_ENDPOINT`：`https://<AccountID>.r2.cloudflarestorage.com`
  - `S3_REGION`：`auto`

---

## 3. 后续持续开发与上线迭代标准流程

由于 Render 已开启 `autoDeploy: true` 绑定 GitHub `main` 分支，日常迭代遵循 **「本地分支开发测试 → PR 跑通 CI → 合入 `main` 自动上线」**：

1. **同步最新主干并拉新功能分支**
   ```sh
   git fetch origin main
   git checkout -b feat/你的新功能 origin/main
   ```
2. **本地开发与自测（零线上影响）**
   - 启动本地开发数据库：`docker compose --env-file .env.local -f compose.dev.yaml up -d --wait`
   - 启动后端（`mock` 模式不花钱）：`cd backend && set -a && source ../.env.local && set +a && AUTO_MIGRATE=true PANEL_GENERATION_MODE=mock go run ./cmd/api`
   - 启动前端热更新：`npm run dev`（浏览器打开 `http://127.0.0.1:4173`）
3. **如果有数据库表结构变更**
   - 在 `backend/migrations/` 下按递增编号新增 `00005_xxx.sql`（包含 `-- +goose Up` 与 `-- +goose Down`），**不要修改已发布的 `00001`～`00004` 文件**，优先采用向后兼容的增量字段/新表。
   - 线上容器启动时因 `AUTO_MIGRATE=true`，会自动对 Neon 数据库幂等执行新增编号的 SQL。
4. **提交前跑一次本地门禁**
   ```sh
   npm run typecheck && npm run check && npm test && npm run build
   cd backend && go vet ./... && go test -race ./...
   ```
5. **提 PR 合入 `main` 触发自动部署**
   - 推送分支并在 GitHub 创建 PR → 等待 `Development checks`（前端 + Go）两项绿灯 → Squash Merge 合入 `main`。
   - **合入 `main` 后 Render 会自动拉取最新代码构建 Docker 镜像并滚动替换线上实例**（约 2–3 分钟完成，无需手动去 Render 点部署）。
   - 部署后访问 `https://yingxiang-studio.onrender.com/api/readyz` 看到 `"status": "ready"` 即代表新版本已生效。
6. **环境变量变更原则**
   - 私密密钥（`DATABASE_URL`、`S3_*`、`ARK_API_KEY`）在 `render.yaml` 中均标为 `sync: false`，只在 Render Dashboard 的 **Environment** 页面维护，绝不写进代码仓库。
   - 非敏感开关（如 `REGISTRATION_ENABLED="false"`、`JOB_DAILY_BUDGET_FEN`）若在 Render Dashboard 调整过，记得同步更新仓库 `render.yaml`，防止将来 Blueprint 同步时覆盖回旧默认值。

---

## 4. 数据备份习惯

1. **作品级一键备份（最推荐）**：每完成或阶段性画好一篇漫画，在工作台点击 **「草稿备份 → 导出完整项目备份包 (.zip)」** 保存到本机，内含剧本 JSON、全部角色参考图、场景道具图与分镜图及 SHA-256 校验，随时可通过「导入备份」无损恢复。
2. **数据库全量备份**：Neon 免费档时间点恢复（PITR）窗口为 6 小时，建议阶段性执行一次导出留档：
   ```sh
   pg_dump "$DATABASE_URL" --no-owner --no-acl -f "yingxiang-neon-$(date +%Y%m%d).sql"
   ```
