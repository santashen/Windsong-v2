# 在 Markdown 文章里嵌入交互式 HTML 和 Mermaid 图表

在文章正文中新起一行，用 `html-live` 代码块包住 HTML。可以粘贴完整页面（从 `<!doctype html>` 到 `</html>`），也可以只放一段 HTML、CSS 和 JavaScript。如果 GPT 返回的是 `html` 代码块，直接把开头的 `html` 改成 `html-live` 即可。前置的文章信息和同步流程保持原样。

## 可以直接复制的示例

圆的面积是 $A = \pi r^2$。拖动滑块，把半径从 2 调到 4，看看面积变成了原来的几倍。

```html-live height=260
<style>
  body {
    margin: 0;
    padding: 18px;
    background: #f0fdfa;
    color: #134e4a;
    font: 16px/1.5 system-ui, sans-serif;
    text-align: center;
  }
  svg { display: block; margin: 0 auto 12px; }
  input { display: block; width: min(100%, 340px); margin: 14px auto; accent-color: #0f766e; }
  output { font-weight: bold; font-variant-numeric: tabular-nums; }
</style>
<svg width="140" height="140" viewBox="-70 -70 140 140" aria-hidden="true">
  <circle r="64" fill="none" stroke="#5eead4" stroke-dasharray="4 4"/>
  <circle id="disk" fill="#99f6e4" stroke="#0f766e" stroke-width="2"/>
  <path id="line" stroke="#0f766e" stroke-width="2"/>
  <circle r="3" fill="#134e4a"/>
</svg>
<label for="radius">半径 <output id="r"></output></label>
　面积 <output id="area"></output>
<input id="radius" type="range" min="1" max="8" value="2">
<script>
  const slider = document.querySelector('#radius')
  function draw() {
    const radius = Number(slider.value)
    document.querySelector('#disk').setAttribute('r', radius * 8)
    document.querySelector('#line').setAttribute('d', 'M0 0 H' + radius * 8)
    document.querySelector('#r').textContent = radius
    document.querySelector('#area').textContent = (Math.PI * radius ** 2).toFixed(2)
  }
  slider.addEventListener('input', draw)
  draw()
</script>
```

半径翻倍，面积变为原来的 **4 倍**。

## 同一篇文章中添加 Mermaid 图表

在上面的演示块结束后另起一段，直接使用标准的 `mermaid` 代码块。已有文章中的同类代码块也会自动绘图，无需重新同步 Markdown。

```mermaid
flowchart LR
  A[拖动滑块] --> B[读取半径]
  B --> C[更新圆的大小]
  B --> D[计算并显示面积]
```

图表和 `html-live` 可交错放置。图表加载完成时，滑块会保留当前值。演示内部独立运行，文章页不会处理演示内部的 Mermaid 源码。图表语法错误或加载失败时会显示原始代码。RSS 阅读器收到的是 Mermaid 源码。

## 写作提示

- 每个演示独立运行。宽度跟随正文，默认高度 480 像素。可以像示例一样设置 `height=260`，只写一到四位数字，高度限制在 80 到 1600 像素之间。内容过高时可以在演示内滚动。
- 普通 `html` 代码块仍显示源码。演示代码中如果有单独一行的三个反引号，外层改用四个反引号。记得闭合代码块，并在前后留空行。
- 建议告诉 GPT：“给我一个可离线运行的单文件 HTML，内联所有 CSS 和原生 JavaScript，用 SVG 或 Canvas 画图，不用 CDN、外部接口或本地存储，适配手机窄屏。”
- 只发布审阅过的内容。演示使用 [iframe 沙箱](https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Elements/iframe#sandbox) 和[内容安全策略](https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/CSP)，限制读取主页面、外部脚本、网络请求、弹窗及表单提交。普通正文里的原始 HTML 沿用原有渲染方式，只有 `html-live` 演示使用此隔离。文章源码公开，请勿包含密钥或私人数据。
- 交互效果在 Windsong 文章页查看。RSS 提供原文链接，其他 Markdown 编辑器可能只显示源码。
