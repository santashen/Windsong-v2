import assert from 'node:assert/strict'
import test from 'node:test'
import { renderMarkdown } from '../src/utils/renderMarkdown.js'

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
