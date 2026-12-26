import { marked, Tokenizer } from 'marked'
import katex from 'katex'

// Consume TeX escapes in pairs, stopping at a closing or a new opening delimiter.
const bracketLatex = /^\\\[((?:[^\\]|\\[^\[\]])+)\\\]/
const bracketBlock = new RegExp(bracketLatex.source + String.raw`[ \t]*(?:\n|$)`)

function renderLatex(latex, displayMode, fallback) {
  try {
    return katex.renderToString(latex.trim(), { displayMode })
  } catch (error) {
    console.error('KaTeX rendering error:', error)
    return fallback.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')
  }
}

// Only the embedded document gets this policy. Keep styles and scripts local
// to the demo, including when the author pastes a complete HTML document.
const demoHeader = `<!doctype html>
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; media-src data: blob:; font-src data:; base-uri 'none'; form-action 'none'">
<meta name="referrer" content="no-referrer">
<meta name="viewport" content="width=device-width, initial-scale=1">
`

function renderCode({ lang, raw, text }) {
  const demo = /^html-live(?:[ \t]+height=(\d{1,4}))?$/.exec(lang)
  if (!demo || !text.trim()) return false

  // Marked also emits a code token for an unfinished fence at EOF.
  const opening = /^ {0,3}(`{3,}|~{3,})/.exec(raw)
  const closing = /\n {0,3}(`{3,}|~{3,})[ \t]*\n?$/.exec(raw)
  if (!opening || !closing?.[1].startsWith(opening[1])) return false

  const height = Math.min(1600, Math.max(80, Number(demo[1] ?? 480)))
  // Escape for the outer attribute exactly once. The browser decodes it
  // before parsing the inner document, preserving JS operators and entities.
  const srcdoc = (demoHeader + text)
    .replaceAll('&', '&amp;')
    .replaceAll('"', '&quot;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')

  return `<iframe class="html-live" title="交互式 HTML 演示" height="${height}" loading="lazy" sandbox="allow-scripts" referrerpolicy="no-referrer" srcdoc="${srcdoc}"></iframe>\n`
}

marked.use({
  renderer: { code: renderCode },
  tokenizer: {
    emStrong(src, maskedSrc, prevChar) {
      // Treat a preceding Han character as a word boundary for **, as in 有**“甲”**.
      if (!/^\*\*(?!\*)/.test(src) || !/\p{Script=Han}/u.test(prevChar)) return false
      return Tokenizer.prototype.emStrong.call(this, src, maskedSrc, '')
    }
  },
  hooks: {
    emStrongMask(src) {
      // In 甲。**和, let ** close even after punctuation. Only change Marked's
      // delimiter scan, keeping UTF-16 offsets aligned with the original text.
      return src.replace(/(?!\*)[\p{P}\p{S}](?=\*\*\p{Script=Han})/gu, char => 'a'.repeat(char.length))
    }
  },
  extensions: [
    {
      name: 'blockLatex',
      level: 'block',
      start(src) {
        // Interrupt the paragraph before a leading minus becomes a Markdown list.
        const index = src.indexOf('\n\\[')
        return index < 0 ? -1 : index + 1
      },
      tokenizer(src) {
        const multiline = /^\$\$[ \t]*\r?\n([\s\S]*?)\r?\n\$\$[ \t]*(?:\r?\n|$)/.exec(src)
        const singleLine = /^\$\$([^\r\n]+?)\$\$[ \t]*(?:\r?\n|$)/.exec(src)
        const match = multiline || singleLine || bracketBlock.exec(src)

        if (!match) return undefined

        return {
          type: 'blockLatex',
          raw: match[0],
          text: match[1]
        }
      },
      renderer(token) {
        return `${renderLatex(token.text, true, token.raw)}\n`
      }
    },
    {
      name: 'inlineLatex',
      level: 'inline',
      start(src) {
        return src.search(/\$|\\\[/)
      },
      tokenizer(src) {
        // Also allow display math surrounded by prose on the same line.
        const display = bracketLatex.exec(src)
        const match = display || /^\$(?!\$)((?:\\.|[^$\\\r\n])+?)\$(?!\$)/.exec(src)

        if (!match) return undefined

        return {
          type: 'inlineLatex',
          displayMode: Boolean(display),
          raw: match[0],
          text: match[1]
        }
      },
      renderer(token) {
        return renderLatex(token.text, token.displayMode, token.raw)
      }
    }
  ]
})

marked.setOptions({
  breaks: true,
  gfm: true
})

export function renderMarkdown(content) {
  return marked(content)
}
