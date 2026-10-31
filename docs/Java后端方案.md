# 映想漫画：Java 后端方案 ADR-003

> **历史方案：已由用户确认的 Go 基线取代。** 当前实现请阅读 [Go 详细设计](Go详细设计.md) 和 [ADR-004](Go后端方案.md)。下文保留当时的 Java 设计与验证记录，不作为当前开发依据。

日期：2026-10-31。当前主后端方向：Java + Spring Boot。用户提出使用 Java，本轮据此调整工程基线；尚未创建后端、安装依赖或验证运行。

## 1. 决定与目标

采用 Java 作为主业务后端语言，前端延续 Vue。目标保持“很多人同时浏览、编辑，漫画生成任务允许排队”。ADR-001 的 Python 和 ADR-002 的 Go 是历史候选；后续实现以本文为当前基线。高并发方案中的流量分离、容量控制与压测要求继续适用。

Java 足以实现这类网络接口、作品事务和异步任务系统，具体承载需要按实际环境验证。语言切换不表示已经获得模型额度，也不构成性能达标证明。

## 2. 当前技术栈

| 层 | 选择 | 用途 |
| --- | --- | --- |
| 前端 | Vue 3 + TypeScript + Vite，Pinia、Vue Router | 项目、角色、故事与分镜界面 |
| 漫画编辑 | Konva + vue-konva | 图片、分格、中文对白与气泡 |
| 后端 | Java 21 + Spring Boot 4.x，Spring MVC | 项目接口、参数校验、模型服务适配与业务状态 |
| 数据访问 | Spring JDBC / JdbcClient + HikariCP | 明确 SQL、事务、数据库连接池 |
| 表结构迁移 | Flyway | 版本化数据库变更 |
| 数据库 | PostgreSQL | 用户归属、漫画项目、角色版本、分镜、候选和任务 |
| 缓存与限流 | Redis | 缓存、跨实例调用配额与速率控制 |
| 生成任务 | RabbitMQ + Spring AMQP + Java worker | 排队、确认、失败处理与独立消费 |
| 文件 | S3 兼容对象存储与按权限配置的 CDN | 照片参考、候选图、采用图和导出 |
| 工程与验证 | Maven Wrapper、JUnit、Docker Compose | 可重现构建、业务/集成验证与本地服务 |

Java 21 是起步兼容基线，不表示必须立即安装或禁止以后升级。Spring Boot 具体补丁版、JDK 发行版和依赖组合在工程骨架中确认并锁定；官方当前系统要求涵盖 Java 21。保留现有 Vue npm 锁文件。

优先采用 Spring MVC 和清楚的事务/任务模型。虚拟线程可在 I/O 负载对照测试后启用；数据库连接、HTTP 在途数和供应商配额依然必须有界，不能将虚拟线程等同于无限并发。

## 3. 模块与运行方式

后端先使用一个工程，按项目、角色、分镜、生成、资源、导出划分模块。API 和 worker 复用业务代码、持久化模型及供应商适配器，通过运行配置分开启动；API 处理短请求，worker 处理生成和导出任务。分别设 CPU/内存、线程/在途请求、连接池与扩容预算。

第一阶段调用托管文本和图像服务，Java 通过 HTTP 即可接入。StoryPlanner 和 PanelRenderer 接口保持独立；故事/分镜结果映射为 DTO 并做结构、角色引用和业务规则校验。若以后确有自定义 Python 模型需求，再为具体算法提供处理模块，不把 Python 业务后端作为当前前提。

已有前端仍为图像示例工作室。Java 方向不要求先重写所有旧界面；新漫画模块与旧数据隔离并保留历史数据。

## 4. 任务链路与一致性

API 校验身份/项目权限、输入版本和可用队列/额度，在数据库事务中写任务和 outbox，随后向 RabbitMQ 发布。任务被持久化接收后返回 202 与任务 ID，浏览器通过项目级查询获取进度。

publisher confirm 用于确认 broker 接收发布，consumer acknowledgement 用于确认消费处理，两者职责不同。需要配置 durable 队列与消息持久化、确认、重试边界，并通过断连/重启验证；单节点开发环境不等于已实现高可用。

worker 加载任务，取得全局供应商在途/速率/预算许可，再发起请求。调用期间不持有数据库事务。保存供应商任务 ID；结果未知时先查询/对账，禁止不加判断地重新调用付费接口。

每格生成有请求幂等键、输入修订与候选记录。消费重复消息不会自动触发新生成；结果保存和采用操作有版本检查。队列不保证业务恰好执行一次，更不能单独保证第三方只收费一次。

失败分类处理：参数或权限问题直接失败；临时问题有限次数退避；供应商结果未知进入待核对；超过边界进入死信/人工审阅，不无限重入队。异步供应商可将提交与后续查询拆为短任务，避免消费者长期占用等待。

RabbitMQ 消费并发和 prefetch 有界；不同 worker 共享供应商并发/速率许可。任务表作为业务状态依据，不把 RabbitMQ 中消息是否存在当成成品完成状态。

## 5. 高并发要求继续保留

- CDN/对象存储承担资源传输；API 尽量无状态，按压测增加实例。
- 连续输入防抖、按格保存、修订号冲突处理；跨格改动用事务。
- HikariCP 按 API 和 worker 全部实例合计连接预算；保留 API 和运维余量。
- 用户待生成数、全局队列长度、供应商并发/RPM、预算、公平调度同时约束接单。
- 队列满、权限不足和资源不足有明确状态；拒绝接单单独计量，不能计作成功。
- 监测普通 API 延迟/错误、数据库等待、队列最老等待、真实生成吞吐和每篇成本。

ADR-002 的 100/500/1000 虚拟用户档位及 p95 初步目标仍只是计划，尚无实际容量成绩。需要在 Java 工程中验证混合流量、worker 忙碌、重复提交、供应商超时和服务重启等场景。

## 6. 开发顺序

1. T02：对齐项目、角色、分镜的数据样例和完整创作流程。
2. T03：建立 Vue 新漫画模块及 Java/Maven 工程骨架，先做项目与分镜保存，类型和接口一致。
3. T04/T07/T08：验证供应商能力，接通结构化分镜和前三格真实生成。
4. 第一条真实任务链路接入 PG 任务表、outbox、RabbitMQ 消费、全局配额与幂等。
5. 完成 8 格、独立对白与导出后，按看板推进故障/负载验证，再扩大用户测试。

暂不创建服务器、云数据库、对象存储账号或付费模型调用。本轮仅统一选型文档，当前软件版本和线上站点未变。

## 7. 官方依据

于 2026-10-31 阅读：

- [Spring Boot 系统要求](https://docs.spring.io/spring-boot/system-requirements.html)：确认当前支持的 Java 与构建工具范围。
- [Spring Boot SQL 支持](https://docs.spring.io/spring-boot/reference/data/sql.html)：JdbcClient/JdbcTemplate、数据源与 HikariCP。
- [Spring Boot 数据初始化](https://docs.spring.io/spring-boot/how-to/data-initialization.html)：Flyway 等迁移方式。
- [Spring Boot AMQP](https://docs.spring.io/spring-boot/reference/messaging/amqp.html)：Spring AMQP 与 RabbitMQ 接入。
- [RabbitMQ 消费确认与发布确认](https://www.rabbitmq.com/docs/confirms)：两类确认的边界与可靠处理要求。
- [Spring Boot 虚拟线程](https://docs.spring.io/spring-boot/reference/features/spring-application.html#features.spring-application.virtual-threads)：开启条件和注意事项，是否启用仍需实际评测。

## 2026-10-31 18:32 · 用户确认与详细设计

用户已明确确认“就用 Java”，本次将 Java + Spring Boot 作为当前实施基线。详细模块、数据修订、接口、队列可靠性、并发、身份资源、部署与验收见 [Java 详细设计](Java详细设计.md)，核心接口见 [OpenAPI 契约](contracts/comic-api.openapi.json)。本文 ADR 保留选型决定，开发以详细设计与看板为准。当前仍未实现后端，不以文档代替运行验证。
