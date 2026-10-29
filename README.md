# 映想 · AI 图像创作工作室

**Vue 3 + Vite** · [版本记录](CHANGELOG.md) · [已发布的基础版本 v0.01](https://github.com/iuxuan/yingxiang-studio/releases/tag/v0.01)

中文文生图网站，以灵感画廊与创作工作台为核心。当前主分支已迁移到 Vue 3 单文件组件，采用 Composition API 管理创作、收藏、记录与弹窗交互。

**当前为示例版本：没有接入生成模型。** 点击「开始生成」会展示预先制作的 AI 示例图片，不会根据访客提示词生成新图片，不产生模型调用费用。画幅调整影响预览裁切，下载保留原图。

![映想 Vue 版首页](docs/screenshots/vue-homepage-desktop.png)

已发布的 `v0.01` 标签保留初始版本快照；这次 Vue 迁移记录在主分支，不覆盖已有 Release。`package.json` 仍使用 `0.0.1`，本次没有创建新的版本标签。

## 本地运行

需要 Node.js `^22.18.0 || >=24.12.0`。依赖版本已锁定在 `package-lock.json`。

```sh
npm ci
npm run dev
```

打开终端显示的地址，默认为 `http://127.0.0.1:4173`。修改端口可使用 `npm run dev -- --port 4174`。

构建和预览生产版本：

```sh
npm run build
npm run preview
```

## 已有功能

- 灵感画廊：关键词搜索、风格筛选、名称排序、作品详情。
- 创作工作台：提示词、风格、画幅、1/2/4 张示例预览与取消操作。
- 复用作品描述与历史创作设置。
- 收藏与创作记录，使用当前浏览器的 localStorage 保存，最多保留 50 条记录。
- 下载示例原图，复制画面描述（需要浏览器允许剪贴板访问）。
- 响应式布局，手机端底部导航，键盘可操作的原生详情对话框。
- 存储异常和损坏记录恢复；示例状态明确标注。
- 首页直接填写画面描述，提示词补充标签，舒适/紧凑画廊布局。
- 删除创作记录后可撤销；迁移后兼容旧版本的浏览器记录。

## 文件结构

```text
index.html                  Vite 页面入口
src/
  App.vue                   应用外壳与页面切换
  main.mjs                  Vue 挂载入口
  styles.css                设计变量、组件样式和响应式布局
  components/               导航、页头、作品卡片、图标与详情弹窗
  views/                    发现/收藏、创作工作台、创作记录
  composables/useStudio.mjs  响应式状态、任务和浏览器交互
  lib/                      示例数据、生成校验、浏览器存储
public/assets/              原始示例图片与图标
tests/                      核心业务与 Vue 状态层测试
docs/                       需求、方案、迭代记录与截图
dist/                       Vite 生产输出，不纳入 Git
vite.config.mjs             Vue 插件与构建配置
.openai/hosting.json         Sites 静态部署配置
```

请修改 `src/` 中的 Vue 源码，Vite 会在开发时热更新。生产构建输出到 `dist/`，不要手工编辑该目录。示例图片仍使用原有的内置 image_gen 资产，提示词见 `docs/示例图片制作记录.json`。

## 检查

```sh
npm run check
npm test
npm run build
```

## 接入真实生成服务

下一版在确定平台后增加服务端生成接口，保留 `src/lib/generation.mjs` 中的请求与结果契约。前端发送 `prompt`、`negativePrompt`、`style`、`ratio`、`count`；服务端负责凭据、模型参数映射、超时和错误处理。真实结果应返回 `mode: "live"` 与持久化图片地址，不复用示例图片标记。

当前静态站点没有 `/api/generate`，也没有用户登录、数据库、订单、积分、真实模型调用或跨设备同步。不要把 API 密钥写入前端、浏览器存储或 Git。接入后需要按对应平台的真实 API 文档实现与验证，不能仅靠示例测试证明真实出图。

## 开发路线

参见 `docs/每日迭代计划.md`，以可运行的小功能作为每天的提交单位。
