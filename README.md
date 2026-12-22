# Windsong Blog

一个基于 Go、Python、Vue 3 和 PostgreSQL 的个人博客系统，支持 Docker 容器化部署和 GitHub Actions 自动化 CI/CD。

项目协作从 [AGENTS.md](AGENTS.md) 开始。查看[当前状态](docs/status.md)、[项目地图与验证方法](docs/project.md)和[重要决策](docs/decisions.md)。

## 功能特性

- 博客系统 - 基于 Git 仓库同步的 Markdown 文章，支持 LaTeX 公式、[Mermaid 图表与交互式 HTML](docs/interactive-html.md)和 RSS 全文订阅
- Slides - 基于 Git 同步演示文稿，支持 PDF 在线阅读
- 相册管理 - 照片展览与后台管理
- AI 批量照片导入 - 将自然语言照片记录解析成可编辑草稿并批量创建
- 管理后台 - API Key 认证的后台管理系统

## 项目结构

```
Windsong-v2/
├── backend/              # Go 后端 API
│   ├── main.go           # 入口文件
│   ├── config/           # 环境配置
│   ├── database/         # 数据库连接
│   ├── models/           # 数据模型 (Post, Photo, Slide)
│   ├── routes/           # 路由配置
│   ├── handlers/         # 请求处理器
│   ├── services/         # 业务逻辑
│   ├── middleware/       # 中间件 (AdminAuth)
│   └── Dockerfile
├── frontend/             # Vue 3 前端
│   ├── src/
│   │   ├── api/          # API 封装
│   │   ├── router/       # 路由配置
│   │   ├── stores/       # Pinia 状态管理
│   │   ├── views/        # 页面组件
│   │   ├── components/   # 公共组件
│   │   └── style/        # 样式文件
│   ├── nginx.conf        # 容器内 Nginx 配置
│   └── Dockerfile
├── db/migrations/        # Flyway 数据库迁移
├── python/               # Python 内部能力服务
├── nginx/                # 主 Nginx 反向代理配置
├── scripts/              # 本地启动脚本
├── .github/workflows/    # GitHub Actions CI/CD
├── docker-compose.yml    # 开发环境 (PostgreSQL + Flyway)
├── docker-compose.prod.yml # 生产环境
└── .env.prod.example     # 生产环境变量模板
```

## 技术栈

### 后端
- Go 1.23 + Gin Web 框架
- GORM - ORM 库
- PostgreSQL 16 + Flyway 数据库迁移
- frontmatter - Markdown 前置数据解析
- Goldmark - RSS 正文 Markdown 渲染

### 前端
- Vue 3 + Composition API (`<script setup>`)
- Vite 5 - 构建工具
- Vue Router - 路由
- Pinia - 状态管理
- Axios - HTTP 客户端
- marked - Markdown 渲染
- KaTeX - LaTeX 公式渲染
- ECharts - 图表可视化
- Three.js - 3D 图形

## 快速开始

一键启动前，请先核实本地数据库与网络隔离设置，见[启动与数据边界](docs/project.md)。在已创建的 Python 环境中安装依赖后启动，例如：

```bash
conda activate windsong
cd python
python -m pip install -e '.[dev]'
cd ..
bash scripts/start-local.sh
```

脚本会启动 PostgreSQL、执行 Flyway 迁移，并同时启动 Python、Go 后端和 Vue 前端。按 `Ctrl+C` 会停止应用进程，数据库容器会继续运行。

### 1. 启动数据库

```bash
docker-compose up -d  # 启动 PostgreSQL + Flyway 自动迁移
```

### 2. 启动后端

```bash
cd backend
cp .env.example .env  # 配置环境变量
go mod download
go run main.go        # http://localhost:8080
```

### 3. 启动前端

```bash
cd frontend
npm install
npm run dev           # http://localhost:5173
```

## API 概览

### 后端 API

业务接口使用 `/api/v1`，完整定义见 [Go 路由](backend/routes/routes.go)。

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/health` | 健康检查 |
| GET | `/rss.xml` | RSS 2.0 全文订阅 |
| POST | `/api/v1/auth/verify` | 验证管理员 API Key |
| GET | `/api/v1/posts` | 获取文章列表 |
| GET | `/api/v1/posts/:slug` | 获取单篇文章 |
| POST | `/api/v1/webhooks/sync` | 同步 Git 仓库文章 (管理员) |
| GET | `/api/v1/photos` | 获取照片列表（分页） |
| GET | `/api/v1/photos/:id` | 获取单张照片 |
| GET | `/api/v1/photos/filters` | 获取筛选选项 |
| POST | `/api/v1/photos` | 创建照片 (管理员) |
| PUT/DELETE | `/api/v1/photos/:id` | 修改或删除照片 (管理员) |
| POST | `/api/v1/photos/ai-import/preview` | 解析非结构化照片记录，返回可审核草稿 (管理员) |
| POST | `/api/v1/photos/batch` | 批量创建照片 (管理员) |
| GET | `/api/v1/slides` | 获取演示文稿列表 |
| GET | `/api/v1/slides/:slug` | 获取演示文稿详情 |
| GET | `/api/v1/slides/:slug/pdf` | 读取 PDF |
| POST | `/api/v1/webhooks/slides/sync` | 触发演示文稿同步 (管理员) |

## 生产部署

### 部署架构

根据[主机 Nginx](nginx/v2.windsong.top.conf)、[前端网关](frontend/nginx.conf)和[生产 Compose](docker-compose.prod.yml)，请求按以下路径转发。

```text
主机 Nginx → 127.0.0.1:9081 → 前端 Nginx
                              ├─ 静态资源与 Vue 页面
                              └─ /api/、/rss.xml → Go :8080
                                                   ├─ PostgreSQL :5432（Flyway 迁移）
                                                   └─ Python :8000
```

### 自动部署（GitHub Actions）

推送到 `main` 或 `develop` 均触发[工作流](.github/workflows/deploy.yml)。即使只改文档、跳过镜像构建，也可能部署。推送和部署前须获授权。
1. 按代码变更构建 backend、frontend、Python Docker 镜像
2. 推送镜像到腾讯云容器镜像仓库
3. SSH 到服务器拉取最新镜像并重启服务

下表仅列出 SSH 连接所需的 Secrets。镜像仓库、数据库、内容仓库及应用配置请对照[部署工作流](.github/workflows/deploy.yml)。

| Secret 名称 | 说明 | 示例 |
|------------|------|------|
| `SERVER_HOST` | 服务器 IP 或域名 | `1.2.3.4` |
| `SERVER_USER` | SSH 用户名 | `root` |
| `SERVER_SSH_KEY` | SSH 私钥 | `-----BEGIN OPENSSH PRIVATE KEY-----...` |
| `SERVER_PORT` | SSH 端口（可选） | `22` |

RSS 元数据可在 GitHub 仓库的 Actions Variables 中配置；未配置时使用下列默认值：

| Variable 名称 | 说明 | 默认值 |
|---------------|------|--------|
| `SITE_URL` | 站点公开根地址，不含末尾 `/` | `https://v2.windsong.top` |
| `RSS_TITLE` | Feed 标题 | `Windsong Blog` |
| `RSS_DESCRIPTION` | Feed 描述 | `Windsong Blog RSS Feed` |
| `RSS_AUTHOR` | 作者邮箱，可留空 | 空 |
| `RSS_MAX_ITEMS` | Feed 最大文章数，范围 1–100 | `20` |

照片解析还需要在 GitHub Actions 中配置 `LLM_API_URL`、`LLM_MODEL` Variables 和 `LLM_API_KEY` Secret。生产环境模板见 `.env.prod.example`。

部署完成后可通过 `https://v2.windsong.top/rss.xml` 订阅。Feed 仅包含已发布文章，并支持 `ETag`、`Last-Modified` 和条件请求缓存。

### 手动部署

仅在获准部署后用于专门的服务器检出目录。以下示例会重置本地修改并覆盖已有环境配置，执行前须核对目标分支并备份。

```bash
# 1. 克隆或更新代码
cd /data/web-dockers/Windsong-v2
git fetch origin
git reset --hard origin/develop

# 2. 配置环境变量
cp .env.prod.example .env
# 编辑 .env 填写实际值

# 3. 使用已授权的腾讯云镜像仓库凭据登录
docker login ccr.ccs.tencentyun.com

# 4. 启动服务
docker-compose -f docker-compose.prod.yml up -d
```

## 历史开发计划

以下清单保留早期设想，部分已实现。实际进度和下一步见[当前状态](docs/status.md)。

### API 规范化
- [ ] 统一响应格式 `{ code, message, data }`，统一错误码体系
- [ ] `swaggo/swag` 自动生成 OpenAPI 文档，Swagger UI 挂载到 `/swagger/`
- [ ] 请求参数校验：`go-playground/validator` + binding tags
- [ ] API 版本化：`/api/v1/`

### 测试体系
- [ ] 后端单元测试：`testing` + `testify`，覆盖 services 层核心逻辑
- [ ] 后端接口测试：`httptest` + Gin 测试模式，覆盖 handlers 层
- [ ] 测试数据库：`testcontainers-go` 启动临时 PostgreSQL
- [ ] 前端组件测试：Vitest + `@vue/test-utils`
- [ ] 前端 E2E 测试：Playwright 覆盖核心用户流程
- [ ] CI 集成：GitHub Actions 加入测试步骤，PR 必须测试通过
- [ ] 代码覆盖率报告

### 结构化日志
- [ ] 后端引入 `zerolog` 或 `zap`，JSON 格式输出
- [ ] 请求日志中间件：记录 request_id、method、path、status、latency
- [ ] 请求链路追踪：中间件注入 request_id 贯穿整个请求生命周期
- [ ] 分级日志：debug / info / warn / error
- [ ] AI Service (Python) 引入 `structlog` 保持日志格式一致

## License

MIT
