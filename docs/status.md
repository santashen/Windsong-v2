# 当前交接 · 2026-12-22

**用户目标**　在博客 Markdown 文章中嵌入 GPT 生成的交互式 HTML。起点为本地 `develop` 的 `d34f82d`，工作区干净，已有两个未推送提交。

**本地已实现**　使用 [`html-live` 写法](interactive-html.md)嵌入完整 HTML 或片段，支持独立样式、脚本、多个演示和指定高度。普通 `html` 代码块继续展示源码。[RSS](../backend/services/rss.go)正文提供原文链接，摘要省略演示源码。无需改动文章同步或数据库。语法和隔离边界见[决策记录](decisions.md)。

## 已验证

| 检查 | 结果与范围 |
| --- | --- |
| Node 23.6.1 | `npm --prefix frontend test` 通过 3 项，含代码转义、公式、多演示、高度限制及未闭合和错误写法回退。[用例](../frontend/test/renderMarkdown.test.js) |
| 生产构建 | `npm --prefix frontend run build -- --outDir "$(mktemp -d)/dist"` 通过。Vite 仍提示部分包超过 500 kB |
| Go 1.26.0 | `(cd backend && go test ./...)` 通过。[RSS 用例](../backend/services/rss_test.go)覆盖正文、摘要、相对链接和普通代码块 |
| Chrome | 本机构建搭配临时模拟接口，在 1200 和 375 像素宽度验证文档示例、完整 HTML 按钮、两段演示独立运行、公式和普通源码。演示读取父页面与本地存储、外部 fetch 均被阻止。另查旧文章、空正文和错误页 |

**复验方法**　在隔离的浏览器测试中用模拟响应拦截 `GET /api/v1/posts/demo`，返回 `{ "code": 0, "data": { "title": "演示", "content": "示例正文" } }`，将正文换成[示例](interactive-html.md)中的 Markdown。访问 `/posts/demo`，等字体加载后将滑块从 2 调到 4，面积应从 12.57 变为 50.27。检查窄屏无横向溢出。网络检查区分演示框和主页面，首页样式已有外部字体引用。浏览器测试使用临时脚本，未引入项目依赖。

**限制与下一步**　按自包含 HTML 设计，未收到用户的真实 HTML 样件，外部库或接口依赖需另行评估。未跑真实文章同步、数据库集成、其他浏览器或线上验证。未推送或部署。发布前先确认分支和已有未推送提交，遵循[授权规则](../AGENTS.md)。
