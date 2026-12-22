let nextDiagramId = 0

export async function renderDiagram(source, availableWidth) {
  const { render } = await import('mermaid')
  return render(`post-diagram-${++nextDiagramId}`, source, {
    availableWidth,
    config: { securityLevel: 'strict' }
  })
}

export async function renderMermaidDiagrams(article) {
  // Only replace Marked's code block. Rewriting the article would reload
  // neighboring html-live frames and lose their current interaction state.
  const blocks = article.querySelectorAll('pre > code[class~="language-mermaid" i]')
  for (const code of blocks) {
    if (!code.isConnected) continue
    const source = code.textContent.trim()
    if (!source) continue

    const pre = code.parentElement
    try {
      const { svg, width } = await renderDiagram(source, pre.clientWidth)
      if (!code.isConnected) continue

      const figure = document.createElement('figure')
      figure.className = 'post-diagram'
      figure.innerHTML = svg
      // Keep wide diagrams readable by scrolling within the figure.
      figure.firstElementChild.style.minWidth = `${width * 0.8}px`
      pre.replaceWith(figure)
    } catch {
      // Leave the original, escaped source intact if loading or parsing fails.
      pre.classList.add('diagram-error')
    }
  }
}
