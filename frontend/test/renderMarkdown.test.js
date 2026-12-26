import assert from 'node:assert/strict'
import test from 'node:test'
import { renderMarkdown } from '../src/utils/renderMarkdown.js'

test('bold spans touch Chinese text without adding spaces', () => {
  for (const text of ['abc', '中文', '“abc”', '（示例）', 'abc。', 'C++', '提示💡']) {
    assert.equal(renderMarkdown(`有**${text}**这种加粗`), `<p>有<strong>${text}</strong>这种加粗</p>\n`)
  }
  assert.equal(renderMarkdown('有**甲。**和**乙**两处'), '<p>有<strong>甲。</strong>和<strong>乙</strong>两处</p>\n')
  assert.equal(renderMarkdown('有**“甲”**和**乙。**两处'), '<p>有<strong>“甲”</strong>和<strong>乙。</strong>两处</p>\n')
})

test('bold next to Chinese text preserves nested Markdown and math', () => {
  assert.equal(renderMarkdown('看**[链接](url)**与**`a**b`**示例'),
    '<p>看<strong><a href="url">链接</a></strong>与<strong><code>a**b</code></strong>示例</p>\n')
  assert.match(renderMarkdown('将**$x$**代入'), /将<strong><span class="katex">.*<\/strong>代入/)
})

test('literal stars, whitespace and non-Chinese punctuation boundaries keep their meaning', () => {
  assert.equal(renderMarkdown('有\\*\\*“甲”\\*\\*和`有**“乙”**字`'), '<p>有**“甲”**和<code>有**“乙”**字</code></p>\n')
  for (const text of ['有**“未闭合', '有** abc **字', 'a**(b)**c', '有*“甲”*字']) {
    assert.equal(renderMarkdown(text), `<p>${text}</p>\n`)
  }
  assert.equal(renderMarkdown('有 **“甲”** 和***乙***'), '<p>有 <strong>“甲”</strong> 和<em><strong>乙</strong></em></p>\n')
})

test('bracketed display math preserves TeX on its own and inside a sentence', () => {
  const tex = String.raw`T^t=f(Ht,Mat,SATt,N1t,N2t) \hat T_t=f(H_t,Ma_t,SAT_t,N1_t,N2_t)`
  const formula = `\\[ ${tex} \\]`
  const expected = renderMarkdown('$$' + tex + '$$').trim()
  assert.match(expected, /class="katex-display"/)
  assert.equal(renderMarkdown(formula).trim(), expected)
  assert.equal(renderMarkdown('例如，' + formula + '。').trim(), '<p>例如，' + expected + '。</p>')
})

test('multiline display math interrupts a paragraph before Markdown parses list markers', () => {
  const html = renderMarkdown(['上文', '\\[', 'x_t = y_t', '- z_t', '\\]', '下文'].join('\r\n'))
  assert.match(html, /<p>上文<\/p>\s*<span class="katex-display">/)
  assert.match(html, /x_t = y_t\n- z_t<\/annotation>/)
  assert.match(html, /<p>下文<\/p>/)
  assert.doesNotMatch(html, /<ul>|<br>/)
})

test('bracketed math coexists with dollars, escaped delimiters and literal code', () => {
  const html = renderMarkdown([
    '\\[x\\] 和 $y$ 和 \\[z\\]',
    '',
    '`\\[code\\]` 和 \\\\[literal\\\\] 和 \\[未闭合',
    '',
    '~~~tex', '\\[sample\\]', '~~~'
  ].join('\n'))
  assert.equal(html.match(/class="katex-display"/g).length, 2)
  assert.equal(html.match(/class="katex"/g).length, 3)
  assert.ok(html.includes('<code>\\[code\\]</code> 和 \\[literal\\] 和 [未闭合'))
  assert.ok(html.includes('<pre><code class="language-tex">\\[sample\\]'))
})

test('invalid TeX stays visible as text and the next display still renders', (t) => {
  t.mock.method(console, 'error', () => {})
  const html = renderMarkdown('\\[\\badcommand{<b>&}\\]\n\\[x^2\\]')
  assert.ok(html.includes('\\[\\badcommand{&lt;b&gt;&amp;}\\]'))
  assert.match(html, /<msup><mi>x<\/mi><mn>2<\/mn><\/msup>/)
})

test('html-live keeps a complete document inside a single sandboxed frame', () => {
  const html = renderMarkdown([
    '# 前言',
    '```html-live',
    '<!doctype html><html><head><style>body { color: red }</style></head>',
    '<body><button title="A &amp; B">点我</button>',
    '<script>const text = "</iframe>"; if (1 < 2 && 2 > 1) console.log("$x$")</script>',
    '</body></html>',
    '```',
    '',
    '结束 **正文**，公式 $x^2$。'
  ].join('\r\n'))

  assert.match(html, /<h1>前言<\/h1>/)
  assert.match(html, /<strong>正文<\/strong>/)
  assert.match(html, /class="katex"/)
  assert.match(html, /height="480"/)
  assert.match(html, /sandbox="allow-scripts"/)
  assert.match(html, /referrerpolicy="no-referrer"/)
  assert.match(html, /Content-Security-Policy.*default-src 'none'.*script-src 'unsafe-inline'/)
  assert.doesNotMatch(html, /<script|<style|<button/)
  assert.equal(html.match(/<\/iframe>/g).length, 1)
  assert.match(html, /title=&quot;A &amp;amp; B&quot;/)
  assert.match(html, /&quot;&lt;\/iframe&gt;&quot;/)
  assert.match(html, /1 &lt; 2 &amp;&amp; 2 &gt; 1/)
  assert.match(html, /&quot;\$x\$&quot;/)
})

test('multiple demos can use different heights and longer fences', () => {
  const html = renderMarkdown([
    '~~~html-live height=220', '<div>1</div>', '~~~',
    '````html-live height=9999', '<pre>', '```', '</pre>', '````',
    '```html-live height=1', '<div>3</div>', '```'
  ].join('\n'))
  assert.deepEqual(html.match(/height="\d+"/g), ['height="220"', 'height="1600"', 'height="80"'])
})

test('ordinary, incomplete, empty and malformed examples stay as code', () => {
  for (const source of [
    '```html\n<script>demo()</script>\n```',
    '```js\ndemo()\n```',
    '```html-live\n<script>demo()</script>',
    '````html-live\n<script>demo()</script>\n```',
    '```html-live\n\n```',
    '```html-live height="100"\n<script>demo()</script>\n```',
    '````md\n```html-live\n<script>demo()</script>\n```\n````'
  ]) {
    const html = renderMarkdown(source)
    assert.match(html, /<pre><code/)
    assert.doesNotMatch(html, /<iframe|<script>/)
  }
})
