# 映想漫画：Go 详细设计与实施计划

文档日期：2026-10-31。用户明确要求将主后端改回 Go，并重新同步 GitHub。本文是当前实施基线，取代此前 Java 详细设计。

**本文是开发设计，不是已上线能力说明。** 当前可运行程序仍是 Vue 图像示例工作室；没有 Go 后端、真实模型、PG、Redis 或 Asynq 实例。软件 v0.01 标签保留，不因这份设计产生新版本。

阅读顺序：[产品计划](漫画产品计划.md) → 本文 → [核心 OpenAPI 契约](contracts/comic-api.openapi.json) → [每日任务看板](漫画迭代看板.md)。选型结论见 [ADR-004](Go后端方案.md)，此前 Python/Java 方案及未确认的候选讨论保留为历史。

## 1. 第一版交付与边界

目标用户是希望把自己或原创角色变成主角的普通人。第一篇交付为 8 格、1–2 位主角、最多 2 个场景、中文对白的完整短篇，允许用户修改故事、逐格重绘、编辑对白并导出。

业务步骤：创建角色 → 确认角色版本 → 讲述故事 → 编辑并确认分镜 → 逐格绘制 → 采用候选 → 独立文字排版 → 阅读与导出。

首个真实表现为清线彩色短篇，优先长条 PNG。国漫向、韩漫向、日漫向分别有预设、样片和验收；未验证的预设不开放为正式支持。视觉预设、条漫/页漫、阅读方向和对白语言分别建模。

这里的高并发指很多用户分别浏览和编辑自己的作品，生成任务允许排队。多人同时协作编辑同一作品、实时 CRDT/OT、长篇连载、支付会员、社区信息流暂不作为首篇依赖。

### 能力状态

| 内容 | 当前状态 | 验证方式 |
| --- | --- | --- |
| Vue 画廊、示例预览、收藏与记录 | 已有源码，生成模块仅返回预制图片 | 现有源码和前端运行检查 |
| 漫画项目、角色、分镜和排版 | 设计中 | 后续界面和项目保存验证 |
| Go API、PG、Asynq、Redis | 本文确定的实施方向，尚未建立 | 后续真实环境和集成验证 |
| 新提示词真实绘制、角色一致性 | 尚未接入 | 供应商小样与真实费用记录 |
| 并发承载、可用性和生成吞吐 | 尚无实测成绩 | 固定环境、混合负载和故障测试 |

## 2. 技术栈与选择理由

| 部分 | 选型 | 决定原因 |
| --- | --- | --- |
| 前端 | Vue 3 + TypeScript + Vite | 复用已有 Vue；新漫画模型使用明确类型 |
| 页面/状态 | Vue Router + Pinia | 项目地址、角色、分镜和候选状态分开管理 |
| 编辑器 | Konva + vue-konva | 受约束的分格、图像和气泡编辑；先验证中文/触控/导出 |
| 业务 API | Go + Gin | 用户已确认语言；实现项目读写、权限、模型适配与任务业务 |
| 结构校验 | Go struct + 严格 JSON 解码 + schema/业务校验 | 校验嵌套数据、未知字段、角色引用、修订号和资源归属 |
| 数据访问 | pgx/pgxpool + 明确 SQL | 检查查询、事务、上下文超时与连接池预算 |
| 数据库迁移 | goose | 版本化 SQL，不在请求或 worker 自动修改表结构 |
| 数据库 | PostgreSQL | 关系和事务为主，JSONB 保存可变配置/不可变输入快照 |
| 任务 | Asynq + 独立队列 Redis + Go worker | 与短请求分开执行生成、查询和导出步骤 |
| 缓存/会话/配额 | 单独的 Redis 实例或明确资源隔离 | 实时缓存、共享会话和跨实例供应商许可，不挤占队列数据 |
| 文件 | S3 兼容对象存储 + 按权限配置的 CDN | 照片、候选、成品与导出不占数据库大字段 |
| 构建/验证 | Go Modules、go test、go vet、竞态及真实组件验证 | 固定依赖，检查并发和 PG/Redis 实际行为 |
| 运行 | Docker Compose；API/worker 不同角色进程 | 首轮小规模部署，分别观测和扩容 |

Go 工具链、Gin、pgx、Asynq、goose 和镜像在工程骨架建立时选择相互兼容的受支持版本，并锁定 go.mod、go.sum、工具版本及镜像。当前没有这些 Go 构建文件，本文不把最新版本字符串当成已经运行通过的组合。

goroutine 用于组织并发，但请求、worker 和外部调用都必须有界；采用 context 传递期限、取消和退出信号。每个请求创建无限后台 goroutine 不能代替持久化队列。关闭浏览器或 context 取消也不等于供应商已经停止绘制。

Asynq 官方提示当前 v0 公共 API 仍可能变化，部分 Lua 脚本可能不兼容 Redis Cluster。实施时锁版本，先验证单节点持久化/受控故障恢复，再按预算选择已验证的可用性方案，不承诺未经验证的 Cluster 部署。

## 3. 整体架构

```mermaid
flowchart LR
    U[用户浏览器 Vue 编辑器] --> E[静态托管或反向代理]
    E --> A[Go Gin API]
    U --> O[私有对象存储与授权资源分发]
    A --> P[(PostgreSQL 项目与任务)]
    A --> R[(Redis 会话缓存与限流)]
    D[Go Outbox dispatcher] --> P
    D --> Q[(Redis 任务队列 Asynq)]
    Q --> W[Go worker]
    W --> P
    W --> R
    W --> M[托管文本与图像服务]
    W --> O
```

API、dispatcher、worker 来自同一个 Go module 的不同入口。API 接收短请求；dispatcher 将 PG 内已接收的任务派发到 Asynq；worker 执行有界步骤。初期 dispatcher 可随 worker 部署，派发者通过数据库租约协调，避免请求进程承担长生命周期任务。

PG 是业务状态依据。队列 Redis 与缓存/会话 Redis 区分资源，队列不得使用可淘汰缓存策略。Asynq 的排队/完成记录不替代业务 job、费用或候选状态；外部输出先成为候选，不直接覆盖用户采用稿。

模型接口归服务端适配器；前端只理解业务任务状态和资源 ID。当前站点只有静态托管，真实 Go 后端、存储和生成访问需要单独部署验证。

## 4. 后端工程组织

以下为待创建目录，不是当前文件清单：

```text
backend/
  go.mod / go.sum
  cmd/
    api/main.go          HTTP 入口
    worker/main.go       Asynq 消费入口
    dispatcher/main.go   Outbox 派发与到期步骤入口
  internal/
    identity/            当前用户、权限与会话
    project/             项目元数据、列表和归档
    character/           人物设定和不可变参考版本
    storyboard/          分镜、格序、对白和布局
    generation/          接单、任务、outbox、候选与供应商接口
    asset/               上传校验、资源授权和删除
    export/              修订快照与成品导出
    platform/
      config/            非敏感配置与校验
      database/          pgxpool 与事务
      queue/             Asynq 接入
      cache/             缓存、会话与全局许可
      storage/           对象存储适配
      httpclient/        外部 HTTP 连接、超时和重用
  migrations/            goose 版本化 SQL
  tests/                 跨模块/真实组件验证
```

模块内区分 handler、service、repository、模型和外部适配；依赖通过小接口和构造函数传入，避免所有业务进入 Gin handler 或一个通用 AIService。供应商参数不会进入页面业务模型。

API、worker、dispatcher 共用领域规则和数据结构，分别有启动/退出流程、并发与连接预算。Gin 请求上下文只在请求生命周期内使用；后台任务从持久化 ID 和独立任务 context 开始。使用信号、超时和有界等待优雅退出，退出中断的远程调用仍需业务核对。

goose 作为受控迁移步骤运行；local/test/prod 环境配置独立。单用户本地替代身份不得随生产配置启用。当前原有前端不要求一次性迁移全部 JavaScript，TypeScript 从新漫画模块逐步引入。

## 5. 数据模型、修订与事务

UUID 用于业务实体，时间使用 UTC 的带时区时间；显示时转换用户时区。费用使用精确十进制类型/NUMERIC 与明确币种，避免浮点累计。ownerId 始终来自服务端身份。

### 5.1 主要数据表

| 表 | 核心字段 | 约束/查询重点 | 引入阶段 |
| --- | --- | --- | --- |
| app_user | id、issuer、subject、created_at | 身份映射唯一；不以邮箱作为不可变主键 | 多用户测试前 |
| comic_project | id、owner_id、title、story_brief、version、structure_revision、render_settings_revision | owner+更新时间分页；软删除与归属检查 | 项目保存 |
| comic_character | id、project_id、name、version、approved_version_id | 项目内引用；设定归属校验 | 角色编辑 |
| character_version | id、character_id、appearance、traits、costume、reference_asset_ids、created_at | 创建后不可变；引用图必须已校验且属于用户 | 角色编辑 |
| storyboard_panel | id、project_id、order_index、version、render_revision、dialogue_revision、cast、shot、action、scene_key、scene_snapshot | 项目内格序；按格保存，图像输入与对白独立修订 | 分镜编辑 |
| panel_dialogue | id、panel_id、speaker_id、kind、text、reading_order、bubble | 有界长度；阅读顺序和说话者检查 | 对白编辑 |
| layout_document | project_id、revision、pages、placements | 一次原子替换布局；引用当前项目的格 | 排版编辑 |
| storyboard_approval | id、project_id、structure_revision、settings_revision、snapshot、created_at | 不可变，记录已确认的 8 格/角色版本 | 分镜确认 |
| asset | id、owner_id、project_id、purpose、object_key、status、content_type、size、hash | 私有访问；上传、校验、就绪、删除状态 | 参考图/真实文件 |
| generation_job | id、owner_id、project_id、panel_id、kind、status、input_snapshot、input_hash、idempotency_key、request_hash、next_run_at、lease_until | 业务状态依据；请求键唯一；可运行任务索引 | 第一条真实任务 |
| generation_attempt | id、job_id、attempt_no、phase、provider、provider_request_id、state、started_at、finished_at | job+attempt 唯一；保存未知结果和供应商身份 | 第一条真实任务 |
| image_candidate | id、panel_id、job_id、asset_id、source_render_revision、source_settings_revision、snapshot_hash | 结果先入候选；同一逻辑结果防重复写 | 分格绘制 |
| panel_adoption | panel_id、candidate_id、version、adopted_at | 每格一个当前采用稿；替换保留历史 | 候选采用 |
| outbox_event | id、job_id、event_type、payload_version、state、available_at、lease_owner、lease_until、published_at | 与接单同事务；按状态/时间/租约扫描 | 第一条真实任务 |
| provider_usage | id、attempt_id、currency、estimated、reserved、actual、cost_state | 明确估算/已预留/已确认/待核对；不当作用户已付费账单 | 真实费用记录 |

首版一个 project 对应一个短篇；章节和共享角色资产库后续再扩展。场景先用项目内 SCENE_1/SCENE_2 稳定标识和输入快照管理，分镜保留 sceneKey；同一标识下的环境/道具设定在确认时统一审阅。镜头描述可以不同，不以描述文字是否相同判断换场。后续扩展独立场景资产，不提前建设复杂世界观数据库。

JSONB 适合人物外观参数、布局和生成输入快照；用户归属、任务状态、采用关系等可查询核心字段保持独立。JSON 数组内的角色/资源引用仍需业务校验，不能误认为数据库自动完成全部 JSON 引用约束。

### 5.2 修订号如何分开

| 修订 | 何时变化 | 对已有画面的影响 |
| --- | --- | --- |
| project.version | 标题/故事说明等元数据改变 | 不自动重新生成图片 |
| structureRevision | 导入/删除/新增/调整格序 | 提示重新审阅叙事与布局 |
| renderSettingsRevision | 画风、形式等绘图设置改变 | 原图保留，新绘制需确认新设置 |
| panel.version | 镜头内容修改或采用候选等格状态变化 | 用于写入冲突判断 |
| panel.renderRevision | 场景、角色版本、景别、动作等绘图输入改变 | 旧结果成为历史候选，需确认再绘制 |
| panel.dialogueRevision | 对白文字、气泡或说话者变化 | 不触发图像调用 |
| layout.revision | 页尺寸、格位置等布局变化 | 优先复用图片，只更新排版与导出 |

输入版本固定在 job.input_snapshot；包含角色版本、场景快照、镜头、表现设置和批准记录。source/current 不一致的候选仍可查看，但不能静默成为当前采用稿。对白修订独立，不能因为用户改一句话就让正常图像任务全部作废。

### 5.3 按格写入与冲突示例

以下是参数化 SQL 设计示意，尚未成为可运行迁移或 Repository：

```sql
UPDATE storyboard_panel AS p
SET primary_action = :action,
    version = p.version + 1,
    render_revision = p.render_revision + 1,
    updated_at = CURRENT_TIMESTAMP
FROM comic_project AS c
WHERE p.id = :panel_id
  AND p.project_id = c.id
  AND c.owner_id = :current_user_id
  AND c.deleted_at IS NULL
  AND p.version = :expected_version;
```

更新 0 行时，在当前用户范围内区分资源不存在和修订冲突：前者 404，后者 409 并返回可用于重新读取的版本信息。不能先读取后无版本条件覆盖。对白替换和对白修订推进在同一事务；格序重排验证 ID 集合并在单次事务完成。

使用 owner+updated_at+id 的稳定游标分页；索引根据实际列表和任务扫描建立。API 与 worker 总连接数统一预算，供应商 HTTP 等待期间不持有连接或数据库事务。

## 6. 核心接口契约

机器可读文件：[comic-api.openapi.json](contracts/comic-api.openapi.json)，OpenAPI 3.1；当前含 24 个路径、27 个操作和 42 个 schema。这是核心开发契约草案，登录回调、账号删除、项目备份等上线接口仍需在对应任务补齐。

### 6.1 约定

- 业务接口前缀 /api；JSON 为 UTF-8；时间为 ISO 8601；服务端生成实体 ID。
- 资源只按当前用户身份访问；不能从 body 里的 ownerId 决定权限。
- 修改带预期修订号。异步任务、项目/候选创建等操作带 Idempotency-Key。
- 同用户/同路由/同键的相同规范化请求重放原业务结果；相同键不同请求返回 409。去重记录至少覆盖客户端重试窗口；付费任务的稳定 ID/供应商记录随任务保留。
- 202 表示任务已写入 PG 与 outbox，不表示 broker 已投递、模型已开工或费用已发生。派发失败可以恢复；积压超过边界时停止接新单。
- 429 为用户速率/额度限制；503 为系统暂时无法接单。可返回 Retry-After；失败和限流不包装成 200 成功。

### 6.2 接口分组

| 场景 | 接口 |
| --- | --- |
| 项目列表/创建 | GET /api/projects；POST /api/projects |
| 项目读取/保存 | GET /api/projects/{id}；PATCH /api/projects/{id} |
| 表现设置 | PUT /api/projects/{id}/render-settings |
| 角色创建/版本/确认 | POST /api/projects/{id}/characters；POST /api/characters/{id}/versions；PUT /api/characters/{id}/approved-version |
| 规划与导入草稿 | POST /api/projects/{id}/storyboard-jobs；POST /api/projects/{id}/storyboard-imports |
| 分镜读取/编辑 | GET /api/projects/{id}/panels；PATCH /api/panels/{id} |
| 对白与格序 | PUT /api/panels/{id}/dialogues；PUT /api/projects/{id}/panel-order |
| 布局读取/保存 | GET /api/projects/{id}/layout；PUT /api/projects/{id}/layout |
| 确认分镜 | POST /api/projects/{id}/storyboard-approvals |
| 绘制一格 | POST /api/panels/{id}/generation-jobs |
| 项目任务/单个任务 | GET /api/projects/{id}/jobs；GET /api/jobs/{id} |
| 请求取消 | POST /api/jobs/{id}/cancel |
| 候选查看/采用 | GET /api/panels/{id}/candidates；POST /api/panels/{id}/adoptions |
| 导出 | POST /api/projects/{id}/exports |
| 资源上传/校验/读取 | POST /api/assets/uploads；POST /api/assets/{id}/complete；GET /api/assets/{id} |

表格中的 {id} 为阅读缩写，精确路径参数名见 OpenAPI。生成分镜草稿和采用草稿分开，模型输出不能自行覆盖用户已经编辑的分镜。

### 6.3 一格生成请求和响应

```http
POST /api/panels/{panelId}/generation-jobs
Content-Type: application/json
Idempotency-Key: render-panel-01-input-v3
X-XSRF-TOKEN: <session-csrf-token>
```

```json
{
  "approvalId": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
  "expectedRenderRevision": 3,
  "expectedRenderSettingsRevision": 1
}
```

```json
{
  "id": "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
  "kind": "PANEL_RENDER",
  "status": "QUEUED",
  "createdAt": "2026-10-31T10:00:00Z"
}
```

以上 ID/时间均为文档示例，不是实际请求。服务端自己从批准记录构造生成输入，不接受浏览器任意指定供应商 URL 或绕过角色确认。

### 6.4 错误格式

```json
{
  "type": "about:blank",
  "title": "分镜已经更新",
  "status": 409,
  "errorCode": "PANEL_REVISION_CONFLICT",
  "detail": "请读取当前分镜并保留本地修改后再保存。",
  "traceId": "example-trace-id",
  "currentRevision": 4
}
```

响应 Content-Type 为 application/problem+json。错误码至少区分项目不可访问、版本冲突、分镜未确认、参考图未就绪、预设未开放、队列满、额度不足、供应商限流、结果待核对和导出失败。第三方原始报错和授权链接不直接透传页面。

## 7. 任务、消息和恢复

### 7.1 业务任务状态

| 状态 | 含义 | 下一步 |
| --- | --- | --- |
| QUEUED | PG 已接单，等待派发或执行 | 获得许可后开始 |
| RUNNING | 正在执行一个有界工作步骤 | 保存供应商身份或本地结果 |
| WAITING_PROVIDER | 供应商明确接受，结果未完成 | 有界、退避地查询 |
| RETRY_WAIT | 确认可以安全重试的临时失败 | 到期后重新派发相同步骤 |
| NEEDS_RECONCILIATION | 是否已生成/收费尚不明确 | 查询供应商或人工核对，不盲目重发 |
| CANCEL_REQUESTED | 用户提出取消，但外部工作可能仍在运行 | 停后续调度、查询真正中止状态 |
| SUCCEEDED | 结果资源和候选/导出记录已持久化 | 用户可审阅、采用或下载 |
| FAILED | 明确失败且自动处理结束 | 提供原因和明确的重试入口 |
| CANCELLED | 已确认无后续工作，必要的供应商状态已核对 | 保留已发生的实际费用口径 |

```mermaid
stateDiagram-v2
    [*] --> QUEUED
    QUEUED --> RUNNING
    QUEUED --> CANCELLED
    RUNNING --> WAITING_PROVIDER
    RUNNING --> RETRY_WAIT
    RUNNING --> SUCCEEDED
    RUNNING --> FAILED
    RUNNING --> NEEDS_RECONCILIATION
    WAITING_PROVIDER --> SUCCEEDED
    WAITING_PROVIDER --> FAILED
    WAITING_PROVIDER --> NEEDS_RECONCILIATION
    RETRY_WAIT --> QUEUED
    RUNNING --> CANCEL_REQUESTED
    WAITING_PROVIDER --> CANCEL_REQUESTED
    CANCEL_REQUESTED --> CANCELLED
    CANCEL_REQUESTED --> SUCCEEDED
    CANCEL_REQUESTED --> FAILED
    CANCEL_REQUESTED --> NEEDS_RECONCILIATION
    NEEDS_RECONCILIATION --> WAITING_PROVIDER
    NEEDS_RECONCILIATION --> SUCCEEDED
    NEEDS_RECONCILIATION --> FAILED
    NEEDS_RECONCILIATION --> CANCELLED
```

图为主要转换，状态更新仍需数据库条件检查。取消可能晚于完成；保留 cancelRequested=true 与真实结果，不能把已经成功的外部生成伪装成未执行。重复取消返回当前状态。

### 7.2 可靠接单和派发

1. API 验证权限、修订、角色引用、预设和接单容量。
2. 在 PG 事务中写 generation_job、稳定请求哈希、费用/额度预留与 outbox_event；去重冲突时返回已有任务或 409。
3. PG 提交后返回 202。dispatcher 用短租约领取到期 outbox，使用短事务与 SKIP LOCKED 等方式；向 Redis 入队不占数据库行锁。
4. dispatcher 将 eventId/jobId/phase 交给 Asynq；使用稳定任务标识减少重复派发。入队返回成功后记录该次派发，但这不等同于磁盘持久化、复制完成或业务完成。
5. Asynq handler 根据 PG 状态、attempt、phase 和租约判断是否执行。重复任务先读取已完成/在途事实，不直接再次调用模型。
6. 工作步骤结果和下一步 outbox 在 PG 提交后，handler 才返回成功；一个步骤成功不代表整篇漫画完成。持久化失败时按明确的基础设施重试策略处理。

PG 与 Redis 不构成跨系统原子事务。若入队成功而派发标记未写入，允许再次派发，业务层必须幂等。Redis 重启或丢失队列后，通过过期派发/可运行 job 的核对补发尚未完成的步骤；补发前必须检查供应商任务和当前租约，不能把所有未完成任务重新生成一遍。

使用 Asynq 去重/TaskID 只减少重复入队，不把它当成永久业务幂等记录。保留 PG job/attempt/outbox，区分去重键保留窗口、Asynq 历史保留和作品/费用记录的生命周期。

### 7.3 消息形状与重试责任

```json
{
  "eventId": "cccccccc-cccc-4ccc-8ccc-cccccccccccc",
  "jobId": "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
  "phase": "RENDER_SUBMIT",
  "schemaVersion": 1
}
```

消息只包含定位信息和版本，worker 从 PG 读取权限/输入快照。图片、完整私人故事、密钥和临时访问 URL 不进消息体。任务版本不支持或消息损坏时停止自动重试并进入隔离记录，不无限循环。

任务按 storyboard.plan、panel.submit、panel.poll、comic.export 等类型分配队列和执行预算。业务重试由 PG 的 RETRY_WAIT/next_run_at 和 outbox 驱动，避免再叠加 Asynq 默认重试造成次数相乘。handler 对已持久化的等待/业务失败可完成当前步骤；基础设施错误的自动重试次数、超时与归档处理在配置中明确并实测。

异步供应商将提交和结果查询拆为短任务；到期查询和业务退避可先由 PG 扫描派发。每个任务有时间上限，全局许可约束远程在途任务，而不是只计算当前有几个 handler 正在运行。

### 7.4 远程调用最关键的歧义

调用前记录 attempt 与供应商幂等键；返回后立即保存 provider_request_id。如果网络在“对方已接受，但我方没收到响应”之间中断，队列重试可能产生第二次收费。

供应商支持幂等/按客户端键查询时使用其能力并实测；只有普通创建接口且无法确认结果时进入 NEEDS_RECONCILIATION，默认停止自动重发。第三方不提供的保证不能靠 Asynq 去重补出。

worker 崩溃后使用 PG 租约、attempt 与供应商状态恢复。分布式许可过期不代表供应商已结束；未知在途工作必须核对，不应释放全部名额继续超额提交。更新结果带执行版本/租约检查，迟到 worker 不覆盖新结果。

Asynq 提供至少一次处理、重试和崩溃恢复等机制，配置与 Redis 持久化/故障行为必须实际测试。缓存 Redis 可有缓存淘汰策略；队列 Redis 不得因缓存淘汰丢任务，生产可用性由持久化、备份、恢复和适用的故障切换共同决定。

## 8. 模型适配与分镜质量

### 8.1 服务端接口职责

| 接口 | 输入 | 输出 |
| --- | --- | --- |
| StoryPlanner | 用户故事、确认角色设定、8 格限制、表现方向 | 可校验的分镜草稿与对白，记录来源/模型 |
| PanelRenderer | 不可变镜头快照、角色/场景参考、表现设置 | 供应商任务身份或已生成的资源 |
| ProviderJobClient | 供应商任务 ID/客户端幂等键 | 查询、真实取消能力、费用状态 |
| AssetStore | 所属项目、文件和访问用途 | 内部资源 ID 与受控访问 |
| ComicExporter | 采用稿、对白和布局的不可变快照 | 成品文件与导出元数据 |

Go 初期通过复用连接的 HTTP client 调托管服务。输出先映射为 Go struct 并通过 JSON/schema 校验，再做业务校验：恰好 8 格、角色数量、角色/场景引用、动作是否可画、对白是否有说话者、阅读顺序是否明确。格式修复次数有上限，并记录文本调用的实际费用。

### 8.2 专业分镜的可检查内容

每格保留叙事目的、景别、视角、单个关键动作、角色/场景、表情、对白和连续性说明。检查环境交代、动作承接、对视关系、道具位置、情绪变化和结尾回报。条漫检查滚动留白；页漫检查格序、视线和气泡顺序。

规则检查只能发现部分结构问题，不能证明专业质量。请不了解脚本的人复述故事，并争取漫画创作者评阅。保存失败样片，区分首稿和经用户多次挑选后的成品。

### 8.3 角色一致性实验

先用同一角色的正面、侧面、情绪变化及一个双人场景筛选服务；通过后扩成 8 格。保存参考版本、模型、参数、实际采用图和全部失败次数。固定 seed 不构成身份一致性保证。

国漫向/韩漫向/日漫向各用同一基准故事对照，再加入生活、对话和简单动作的不同案例。自拍个性化另用自愿提供的样本验证，原创角色通过不能代替真人辨识验证。模型和供应商待实验后确定。

## 9. 文字、画布和导出

对白由应用作为独立文字层管理；生成图尽量留出气泡位置，不依赖模型把中文画正确。文字在 DOM 输入框编辑，再同步到画布；提供列表编辑入口，照顾键盘与小屏使用。

气泡与面板使用归一化位置；服务端检查位置/宽高、x+width、y+height 和页索引。选中、拖动、缩放、撤销/重做是编辑命令，撤销栈与持久化文档分开。改文字/布局不创建绘图任务。

导出请求锁定格序、布局、对白修订及采用图 ID。worker 从这一快照导出，期间编辑不会混入一半新一半旧的结果。文件资源就绪后才标 SUCCEEDED；不是生成一个下载地址就算完成。

先按页或条漫段落渲染，限制像素尺寸与内存；加载字体和授权图片后再绘制。首个 PNG 必须实际打开，检查中文、气泡、裁切、格序和透明度；PDF/分页格式分别验证，不把浏览器预览等同于文件正确。

## 10. 身份、资源和照片

多用户内测前对接 OIDC 身份提供方，由 Go 服务端使用经验证的协议库校验身份、issuer/audience 和登录流程状态；具体提供方与依赖版本随地域/预算确定。不自行设计密码或 token 签名协议，也不能把用户填写的 ownerId 当成身份。

规划使用随机不透明会话 ID 的 HttpOnly/Secure/SameSite Cookie，会话与失效状态跨 API 副本共享。写入接口保留 CSRF token/来源校验；OpenAPI 的 Cookie 与 X-XSRF-TOKEN 约定保持不变。Go/Gin 并不自动完成这些措施，需要明确中间件、登录集成和真实多身份测试。同源部署优先，跨域需求另行明确。

原型若先用单用户身份，只在本地受控环境启用；上线配置关闭该替代路径。项目、角色、候选、任务和文件查询都校验归属，包括签发下载 URL 和取消任务。

照片上传流程为创建受控上传票据 → 上传私有隔离区 → 提交完成 → 检查实际字节、类型、尺寸、哈希和可解码性 → READY。票据声明不替代服务端检查。初步入口限 JPEG/PNG、20MiB；数值为设计上限，结合供应商与体验实测调整。处理解码和导出前限制像素和内存。

确认角色和用途后才把参考图交给配置好的供应商；前端不任意传入可抓取 URL。删除覆盖原始参考、派生资源、备份/缓存和供应商能力范围，按实际结果给出状态。GitHub 仅保存原创设计样例，不保存用户真实照片、私人故事、数据库导出或凭据。

## 11. 并发、队列与成本预算

### 11.1 三种容量分别测量

| 容量 | 主要限制 | 处理方式 |
| --- | --- | --- |
| 浏览与读取 | API、连接池、索引、图片带宽 | CDN、分页、缓存、API 实例扩展 |
| 编辑与保存 | 写频率、事务、同一行冲突 | 防抖、按格写、修订与短事务 |
| 真实生成 | 供应商并发/RPM、生成时间、预算 | 有界队列、全局许可、公平调度与重试控制 |

API 和 worker 的 pgxpool 最大连接数按全部实例累计，并给运维留余量。新增 API 副本前先检查数据库与缓存连接负载；增加 max_connections 会增加资源分配，不能按在线用户数一比一配置。

限流至少有用户普通请求、用户活跃生成、全局可接受积压、供应商 RPM/在途任务、预算等维度。Redis 原子更新可实现实时许可；财务/任务事实回写 PG。Redis 不可用时停止依赖全局配额的新生成调用，而不是每个 worker 自行放开额度。

公平性由应用调度实现：小用户能获得处理机会，大批次不能占满全部许可；单篇可以逐格交错调度。队列有长度和等待阈值，超过边界返回明确的稍后再试。等待时间只给基于实测吞吐的估计，不宣传精确队列位置。

### 11.2 一个假设算例

假设允许 20 格同时绘制，每格平均 30 秒，理想吞吐为 40 格/分钟，即 8 格作品约 5 篇/分钟，尚未计入参考图、文本、失败、重试和额外限额。1000 人同时各交 8 格就是 8000 格，理想清空需约 200 分钟。

以上仅解释容量关系，不是模型供应商配额或产品成绩。浏览容量增加不会自动增加生成吞吐；接单范围必须符合实际额度和可接受等待。

### 11.3 成本口径

每篇总成本包括故事/分镜、参考图、首稿、全部重试/失败调用、文件和导出。按 attempt 记录估算、预留、已确认和待核对状态，实际账单未确认时不写为零。

第一阶段只做内部预算与用户额度，不自动扩展支付系统。预算不足时停止接新生成；取消不能自动等同退款。付费方案在成品采用率、复用意愿与每篇成本有证据后决定。

## 12. 配置、部署和运维

### 12.1 配置分类

| 配置 | 内容 | 管理方式 |
| --- | --- | --- |
| 构建版本 | Go 工具链、Go Modules、goose、镜像 | 锁 go.mod/go.sum、迁移工具和镜像 |
| PG | URL、账号、API/worker 连接池上限 | 环境变量/秘密管理；按所有实例累计 |
| 队列 Redis | 地址、持久化、队列、并发、超时、归档/重试策略 | 不可淘汰任务；重启/丢失后的 PG 核对补发 |
| 缓存/会话 Redis | 地址、命名空间、有效期和资源预算 | 与任务隔离；全局许可故障时限制新生成 |
| Provider | 供应商、模型 ID、密钥、超时、RPM/并发 | 服务端配置，HTTP client 复用连接 |
| AssetStore | bucket、endpoint、授权有效期、对象前缀 | 私有资源、生命周期与删除任务 |
| Admission | 每用户待办、总队长、预算、重试次数 | 首次真实实验前确定具体值 |

不在未测量前给生产并发和连接池数。开发默认值可以较小，但注明环境。多个 worker 的在途上限必须合计，不能每个进程都独立使用供应商全部额度。

### 12.2 运行路径

当前仍按根目录 README 运行 Vue。未来 Go 骨架建立后再提供真实的 go build/go test/Compose 命令与健康检查；计划目录不表示已有可执行后端。

本地先单 API、单 worker、dispatcher 及受控 PG/Redis。真实内测再选择主机/对象存储，验证到供应商的网络、授权资源读取、进程退出、服务重启和数据恢复。开发单节点不等于生产高可用。

部署顺序为备份/验证 goose 迁移 → 兼容性迁移 → API → dispatcher/worker → 健康及业务探针 → 小流量验证。应用回滚不假设数据库能直接反向迁移；优先向后兼容的增量表结构变更。实际演练 PG、队列及对象资源恢复和供应商对账。

使用 Go 信号/context 和有界退出时间关闭 HTTP server、停止新任务领取、等待正在持久化的步骤；超过窗口的工作通过租约/业务状态恢复，不能单凭进程已退出就标成取消。

## 13. 验证矩阵和发布门槛

| 层 | 必须验证的行为 | 合格证据 |
| --- | --- | --- |
| 前端/项目 | 保存重开、旧图片记录兼容、未保存提示 | 真实浏览器操作记录与持久化结果 |
| 权限 | 两个用户互相不能读/改项目、任务、候选、照片 | 多身份接口测试 |
| 修订 | 两次并发修改发生 409；未覆盖本地稿 | 真实 PG 集成测试 |
| 对白 | 改文字/气泡不发起图像请求 | 请求记录与图片候选保持 |
| 任务 | 同键同请求返回同任务；同键异请求冲突 | 接口/数据库证据 |
| 队列 | 入队失败、Redis 队列丢失、重复投递、worker 重启可恢复 | 真实 Redis/Asynq/PG 故障实验 |
| 供应商 | 超时已受理进入核对，不盲目重画 | 故障适配器记录，及真实服务语义检查 |
| 版本 | 迟到结果入历史候选，不覆盖新稿 | 输入快照、候选与采用记录 |
| 导出 | 实际文件中文字、格序和图片正确 | 导出文件打开复核 |
| 质量 | 人物辨识、双人串位、故事可复述 | 样片、失败样例和人审记录 |
| 成本 | 包含失败与重试；未知费用不当作零 | 脱敏记录和账单核对 |

后端使用 go test/go vet，并在对应并发模块做竞态检查；通过测试容器或受控 Compose 验证真实 PG/Redis/Asynq 行为。mock 供应商只证明处理逻辑，不证明角色一致性、真实耗时或账单；数据库特有行为必须在 PG 上验证。

压测按 100/500/1000 虚拟用户逐级推进，固定机器、实例、数据量、请求组成和用户间隔，分别报告实际 QPS。初步体验目标为普通读取 p95≤300ms、保存/提交 p95≤500ms、非预期错误率<1%；模型完成时间单列。指标是待验证目标，不能声称已达到。

主动限流/拒绝单独报告，不能通过拒绝大部分请求来“达成”延迟目标。混合负载检查 worker 忙碌时 API 是否仍可用，队列是否稳定、最老等待是否增长。观测 CPU、Go 堆/GC、goroutine 数量、连接池等待、锁等待、队列长度/年龄、供应商在途和每篇成本。

本轮对文档/JSON/引用的检查不属于上述运行验收。正式漫画内测版本需真实完成 8 格、保存恢复、独立对白、下载文件、基本权限与额度控制，然后邀请 5–10 位目标用户测试。

## 14. 每日实施顺序

沿用 [20 个工作单元看板](漫画迭代看板.md)，以最新 Go 方案为依据。每次交付一个可审阅结果，大任务拆分，不把计划日期当完成事实。

| 工作单元 | 具体落地 | 验收产物 |
| --- | --- | --- |
| 本次规划 | Go 确认、详细设计、接口和样例、GitHub 同步 | 文档与可核验提交 |
| T02 | 角色—故事—分镜—阅读的贯通原型 | 8 格样例与可操作流程 |
| T03 | TypeScript 模型、Go 骨架、PG 项目/分镜保存 | 保存重开与修订冲突结果 |
| T04 | 供应商参考/双人/动作小样与费用比较 | 真实失败和成本记录 |
| T05–T08 | 角色确认、结构化规划、前三格绘制 | 同一参考版本的真实结果 |
| T09–T10 | 候选、局部重试和完整 8 格 | 保留满意格的真实短篇 |
| T11–T14 | 对白、导出、任务恢复和额度 | 文件、故障与成本证据 |
| T15–T18 | 三套表现分别验收、备份/权限/压测 | 分模式样片和运行记录 |
| T19–T20 | 用户试用、修复与内测发布 | 完成率、卡点和后续决策 |

真实任务的持久化/幂等/基本限额从首条调用就加入，T13–T14 是补齐恢复与故障验收，不是允许前面先无界调用。T04 需要凭据与实验预算时再确定，不影响编辑器和保存工作。

每次收尾记录任务、变化、验证、是否真实模型、费用口径、证据与下一项。用户说“继续映想漫画”时从看板恢复；没有创建每天自动运行或自动提交的日程。

## 15. 仍需用证据决定的内容

已确定 Go 主后端、Vue 前端、PG 数据模型方向、Asynq/Redis 任务模式和首篇 8 格范围。

工程骨架阶段锁具体依赖/镜像与启动方式；模型实验阶段选供应商、真实参数与预算；部署阶段选地域/主机/对象存储/身份提供方；用户测试后再定收费和扩展范围。每项选择在相关证据出现时更新本文件与看板，维护唯一当前基线并保留决策历史。

## 16. 官方参考与证据边界

于 2026-10-31 核对。以下支持工具能力，不证明当前项目已安装、兼容或完成压测：

- [Gin 文档](https://gin-gonic.com/en/docs/)：HTTP 路由、JSON binding/validation 和中间件入口。
- [Go Modules](https://go.dev/doc/modules/managing-dependencies)：模块与依赖管理。
- [Go context](https://pkg.go.dev/context)：请求/任务期限、取消和退出信号。
- [pgxpool](https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool)：连接上限、事务与池等待统计。
- [goose](https://pressly.github.io/goose/)：版本化 SQL/Go 迁移。
- [Asynq 官方仓库](https://github.com/hibiken/asynq)：任务执行/重试/恢复，及 v0 API、Redis Cluster 兼容限制。
- [PostgreSQL SELECT](https://www.postgresql.org/docs/current/sql-select.html)：队列式领取的行锁与 SKIP LOCKED 行为。
- [OpenAPI 3.1](https://spec.openapis.org/oas/v3.1.0.html)：机器可读接口格式。

产品比较、分镜基准与费用假设见产品计划，不能把其他工具的功能当成当前能力。


## 17. 本次 Go 文档修订检查

检查时间：2026-10-31 19:00。OpenAPI 3.1 结构通过；27 个业务操作、42 个 schema 与原契约保持，语言/会话描述更新为 Go。样例与文档请求/响应完成 26 次 schema 校验，消息引用、8 格角色/场景引用与布局边界一致。当前入口和 Go 详细设计没有遗留的 Java 实现依赖，Java 快照正文保留并加历史提示。Markdown 相对链接、代码围栏和历史追加检查通过。

本次只有文档与契约修改；没有 Go 工程，因此未执行 go test、运行服务、模型生成或压测。原有 Vue 程序和软件标签保持。

## 2026-11-01 · 本地账号实施补充

用户要求补齐登录/退出，本轮先实现只绑定 loopback 的开发账号服务，账号使用 PG + bcrypt，随机不透明会话、HttpOnly/SameSite Cookie、CSRF/来源校验和会话轮换。APP_ENV 仅接受 development/test，实际接口与验证见 [账号与字号调整](账号与字号调整.md)。这不是公网 OIDC 提供方选型的替代，公网身份方案与上线门槛仍按第 10 节执行；没有自行设计密码算法或签名协议。

漫画项目仍在当前浏览器按账号分空间保存，未完成 T03 的服务端项目模型、修订冲突或云端同步。

---
