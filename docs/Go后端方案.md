# 映想漫画：Go 后端方案 ADR-004

日期：2026-10-31。状态：用户明确要求改回 Go；这是当前实施基线。当前仅更新设计，后端尚未实现。

## 1. 决定

主业务后端采用 Go + Gin。前端 Vue、漫画产品定位、首篇 8 格范围、PG 数据和业务接口继续保留。Java ADR-003 与详细设计改为历史快照，已有提交/版本保留；ADR-002 的 Go 候选升级为本次明确的实施方向。

## 2. 当前技术栈

| 部分 | 选型 |
| --- | --- |
| 前端 | Vue 3 + TypeScript + Vite，Pinia、Vue Router |
| 排版 | Konva + vue-konva |
| API 与任务业务 | Go + Gin；同一 Go module 的 API/worker/dispatcher 入口 |
| 数据库与连接池 | PostgreSQL + pgxpool；明确 SQL 与事务 |
| 迁移 | goose |
| 任务 | Asynq + 专用 Redis + Go worker |
| 缓存/会话/全局许可 | Redis，与队列资源隔离 |
| 文件 | S3 兼容对象存储与按权限配置的 CDN |
| 构建/验证/运行 | go.mod/go.sum、go test/go vet、竞态检查、Docker Compose |

具体工具链和依赖组合在工程骨架中验证后锁定，不虚构已经存在的 go.mod 或后端启动命令。主业务链路不再使用 Spring Boot、HikariCP、Flyway、RabbitMQ；历史文档保留原文与失效提示。

## 3. 业务与容量边界

用户希望多人浏览和编辑保持流畅，真实生成可排队。API 处理短请求，PG 保存任务与 outbox，dispatcher 负责派发，worker 以全局并发/RPM/预算限制调用供应商。高并发承载需要真实压测，不因换语言自动成立。

分镜按格及修订号保存，对白/布局不触发图像生成。候选带不可变输入版本，用户显式采用。接口契约和 8 格样例继续使用；契约是设计草案，不是线上接口。

## 4. 队列可靠性调整

使用 Asynq 的 Redis 队列，不沿用 RabbitMQ publisher confirm 或消费 ACK 配置。入队成功不等于业务或供应商完成；handler 在 PG 持久化当前步骤后成功返回。PG 保留 job/attempt/outbox，恢复时核对未完成工作，避免 Redis 队列丢失后直接重新绘制。

Asynq 的至少一次语义和去重不是业务恰好一次保证。稳定请求键、执行租约、供应商 ID、输入版本与未知结果对账继续必需。明确区分业务 RETRY_WAIT 与 Asynq 基础设施重试，避免重试次数相乘。

队列 Redis 不采用缓存淘汰策略；全局限额故障时限制新生成。Asynq 官方当前提示 v0 API 与 Redis Cluster 兼容限制，工程阶段需锁版本并验证适用部署。

## 5. 后续依据

- [Go 详细设计](Go详细设计.md)：模块、数据、接口、状态、任务、权限、部署与验收。
- [OpenAPI 3.1](contracts/comic-api.openapi.json)：业务契约保持，语言元数据更新为 Go。
- [漫画迭代看板](漫画迭代看板.md)：下一项仍是 T02 流程原型，T03 改为 Go/PG 骨架。

本轮没有增加真实生成、启动 Go 服务、压测、创建云资源或改变已有 v0.01 标签；GitHub 同步以本次提交记录为准。
