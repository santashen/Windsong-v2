# Windsong 项目地图

从 [AGENTS.md](../AGENTS.md) 和[当前状态](status.md)开始。这里按任务定位实现与验证入口。产品优先级见状态页，重要选择见[决策记录](decisions.md)。

## 从页面追到数据

[Vue 路由](../frontend/src/router/index.js) → 页面与 [Pinia stores](../frontend/src/stores/) → [Axios 客户端](../frontend/src/api/index.js) → [Go 路由](../backend/routes/routes.go) → [handlers](../backend/handlers/) → [services](../backend/services/) → [数据模型](../backend/models/) 与 [Flyway 迁移](../db/migrations/)。Go 的 JSON 业务接口前缀是 `/api/v1`，客户端会解包成功响应。RSS 与 PDF 直接返回对应格式。

| 场景 | 数据与边界 | 优先查阅 |
| --- | --- | --- |
| 博客与订阅 | 外部 Git 仓库的 Markdown 经同步写入 PostgreSQL，公开订阅入口为 `/rss.xml` | [HTML 与 Mermaid 示例](interactive-html.md)、[文章同步](../backend/services/post.go)、[RSS](../backend/services/rss.go)、[Markdown 渲染](../frontend/src/utils/renderMarkdown.js)、[图表渲染](../frontend/src/utils/renderMermaid.js) |
| 相册与管理 | 公开浏览。管理员可调用内部 Python 服务解析照片描述，预览草稿与批量写入分开 | [后台 API](../frontend/src/api/admin/photos.js)、[照片处理](../backend/handlers/photo.go)、[元数据解析](../python/src/windsong_python/services/photo_metadata.py) |
| Slides | 独立内容仓库以子目录和 `slide.yaml` 组织。Go 同步元数据并缓存 PDF，PPT/PPTX 交给 Python 转换 | [同步与缓存](../backend/services/slide.go)、[转换依赖](../python/README.md)、[PDF 阅读器](../frontend/src/components/slides/SlideViewer.vue) |
| 部署与代理 | Vite 开发代理与生产 Nginx 都转发 API 和 RSS。检查真实触发条件再评估外部操作 | [Vite](../frontend/vite.config.js)、[Nginx](../frontend/nginx.conf)、[生产 Compose](../docker-compose.prod.yml)、[Actions](../.github/workflows/deploy.yml) |

## 从仓库根目录验证

选与改动相关的行。记录运行环境、结果和未覆盖的行为。构建成功只说明能打包，涉及用户流程还要按验收条件检查实际表现。

| 改动 | 检查 | 前提与补充 |
| --- | --- | --- |
| 文档、交接 | `git diff --check`，暂存后用 `git diff --cached --check` | 从入口逐个检查相关链接和命令，确认新资产会随 Git 交付 |
| Go | `(cd backend && go test ./...)` | [Go 版本与依赖](../backend/go.mod)。改接口时对照 [API 与测试约定](../CLAUDE.md) |
| 数据库 | `(cd backend && go test -tags integration ./...)` | [测试工具](../backend/testutil/testdb.go) 使用 Docker 临时 PostgreSQL 与 Flyway，可能拉取镜像。覆盖范围以带标签的测试为准 |
| Python | `(cd python && python -m pytest -q && ruff check .)` | Python ≥ 3.11，在隔离环境中按 [pyproject.toml](../python/pyproject.toml) 安装开发依赖，见 [Python 说明](../python/README.md) |
| Vue | `npm --prefix frontend test` 和 `npm --prefix frontend run build` | 全新环境先在 `frontend/` 执行 `npm ci`。Node 内置测试运行器覆盖 [Markdown 渲染](../frontend/test/renderMarkdown.test.js)和 [Mermaid 图表](../frontend/test/renderMermaid.test.js)。页面改动另查正常、空白与错误状态 |

## 启动与数据边界

- [README](../README.md) 提供项目概览。按[根目录模板](../.env.example)和[生产模板](../.env.prod.example)辨认配置名，实际读取以 [Go 配置](../backend/config/config.go)和 [Python 配置](../python/src/windsong_python/config.py)为准。Go 使用 `PYTHON_SERVICE_URL`，旧版后端样例中的 `AI_SERVICE_URL` 已过时。
- 仅需测试时可直接用上表。联调前准备隔离的本地数据和 Python 环境，再运行 `bash scripts/start-local.sh`。[脚本](../scripts/start-local.sh) 读取根目录 `.env`，启动 PostgreSQL、执行迁移，必要时安装前端依赖，启动 Python 8000、Go 8080、Vue 5173。中断后数据库仍运行。服务可能监听所有网卡，[管理中间件](../backend/middleware/auth.go) 在密钥为空时放行，注意隔离网络并配置本地测试密钥。
- [内容同步](../backend/services/git.go) 会重置和清理检出目录，且可能删除数据库中已从源仓库移除的内容。使用独立可丢弃的目录与测试库，禁止指向工作区、原稿或个人资料目录。真实 Webhook、内容同步和外部模型调用遵循[权限规则](../AGENTS.md)。

## 资产如何归档

- 当前任务、验收条件、用户反馈、验证摘要与下一步维护在 [status.md](status.md)。替换旧快照，历史用 `git log -p -- docs/status.md` 追溯。
- 影响后续工作的取舍记入 [decisions.md](decisions.md)。复杂需求可裁剪[产品](prd-template.md)与[技术设计](tdd-template.md)模板。旧版[计划](../.claude/plans/)用于查历史，先核实是否仍适用。
- 复现用例优先放在对应模块的测试中，通用脚本放 [scripts/](../scripts/)。当知识、实验或流程值得单独成文时再建专题文件，在本页关联用途、使用条件和验证方法。
