# 当前交接 · 2026-12-22

**用户目标**　修复 Markdown 的 Mermaid 图表显示，确保与交互式 HTML 混排时互不干扰。用户已授权验证后直接提交并推送至 `develop`。该分支推送会触发部署，按用户此前要求无需等待长时间的部署任务结束。

**已验证**　基线 `862f913` 已推送，原本 Marked 仅生成 `pre > code.language-mermaid`。现在[文章页](../frontend/src/views/BlogPost.vue)在正文更新后调用[图表渲染器](../frontend/src/utils/renderMermaid.js)，按需加载 Mermaid 13.0.0，逐个替换成功渲染的代码块。绘图不重写整篇正文，避免重新加载 `html-live`。语法或加载错误保留源码。无需修改文章、数据库、RSS 或 HTML 沙箱。

## 验证记录

- Node 23.6.1 执行 `npm --prefix frontend test`，6 项通过，覆盖[原有 Markdown](../frontend/test/renderMarkdown.test.js)及[混排、重复图表、错误后继续绘图](../frontend/test/renderMermaid.test.js)。
- 本机直连 npm 官方源遇到 TLS 连接重置。通过 npm 镜像取得依赖，在临时目录使用锁文件和镜像执行 `npm ci --ignore-scripts`、测试与 Vite 生产构建均通过。仓库锁文件沿用官方源和完整性校验，未改全局设置。构建仍提示部分包超过 500 kB，Rollup 忽略了依赖注释中的优化标记。
- Chrome 使用本地构建和模拟文章验证 375、1200 像素宽度。先延迟加载 Mermaid，点击第一个 HTML 按钮，再放行绘图。计数保留，两个演示可独立操作。重复的流程图、中文时序图和公式正常，错误图保留源码。另测无图文章不请求绘图库，阻断模块加载时回退到源码。

**复验与边界**　用隔离浏览器模拟 `GET /api/v1/posts/demo`，把[示例](interactive-html.md)的滑块和图表放入成功响应的 `data.content`，访问 `/posts/demo`。延迟图表脚本期间把滑块从 2 调至 4，图表出现后面积仍应为 50.27。测试使用临时脚本，未同步真实文章。线上效果待部署后核实，后续操作遵循[授权规则](../AGENTS.md)。
