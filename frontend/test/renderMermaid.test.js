import assert from 'node:assert/strict'
import test from 'node:test'
import { renderMarkdown } from '../src/utils/renderMarkdown.js'
import { renderDiagram } from '../src/utils/renderMermaid.js'

test('mixed Markdown keeps diagram sources separate from demos, code and math', () => {
  const html = renderMarkdown([
    '```mermaid', 'flowchart LR', '  A[开头] --> B[结尾]', '```',
    '```html-live', '<pre><code class="language-mermaid">nested</code></pre>',
    '<button onclick="this.textContent=1">0</button>', '```',
    '~~~mermaid', 'sequenceDiagram', '  Alice->>Bob: Hello', '~~~',
    '```html', '<div>example</div>', '```',
    '', '公式 $x^2$'
  ].join('\r\n'))

  assert.equal(html.match(/<pre><code class="language-mermaid">/g).length, 2)
  assert.match(html, /A\[开头\] --&gt; B\[结尾\]/)
  assert.match(html, /<iframe[^>]+&lt;button onclick=/)
  assert.match(html, /<pre><code class="language-html">/)
  assert.match(html, /class="katex"/)
})

test('repeated flowcharts have independent SVG IDs and readable labels', async () => {
  const source = 'flowchart LR\n  A[开始] --> B[结束]'
  const desktop = await renderDiagram(source, 720)
  const mobile = await renderDiagram(source, 280)
  assert.match(desktop.svg, /^<svg /)
  assert.match(desktop.svg, /开始/)
  assert.match(mobile.svg, /结束/)
  assert.ok(mobile.width <= 280)
  const id = svg => svg.match(/<svg [^>]+id="([^"]+)"/)[1]
  assert.notEqual(id(desktop.svg), id(mobile.svg))
})

test('an invalid diagram rejects without breaking the following sequence', async () => {
  await assert.rejects(renderDiagram('flowchart LR\n A[', 720))
  const { svg } = await renderDiagram('sequenceDiagram\n  作者->>读者: 你好', 720)
  assert.match(svg, /你好/)
})
