<template>
  <section ref="viewer" class="slide-viewer" aria-label="幻灯片播放器" tabindex="-1">
    <div ref="screen" class="slide-screen" :aria-busy="!pdfError && renderedPage !== currentPage">
      <canvas
        v-show="renderedPage && !pdfError"
        ref="canvas"
        role="img"
        :aria-label="`第 ${renderedPage} 页，共 ${pageCount} 页`"
      ></canvas>
      <div v-if="pdfError" class="screen-status" role="alert">
        <p>{{ pdfError }}</p>
        <button type="button" @click="retry">重试</button>
      </div>
      <p v-else-if="!renderedPage" class="screen-status" role="status">正在加载演示文件…</p>
    </div>

    <div class="slide-controls">
      <div class="page-controls">
        <button type="button" :disabled="currentPage <= 1" @click="goToPage(currentPage - 1)">
          <span aria-hidden="true">◀</span> 上一页
        </button>
        <form class="page-jump" novalidate @submit.prevent="commitPage">
          <input
            v-model="pageInput"
            type="number"
            inputmode="numeric"
            aria-label="页码"
            min="1"
            :max="pageCount || 1"
            :disabled="!pageCount"
            @blur="commitPage"
          />
          <span>/</span>
          <span aria-label="总页数">{{ pageCount || '–' }}</span>
        </form>
        <button type="button" :disabled="currentPage >= pageCount" @click="goToPage(currentPage + 1)">
          下一页 <span aria-hidden="true">▶</span>
        </button>
      </div>
      <progress :value="pageCount ? currentPage : 0" :max="pageCount || 1" aria-label="演示进度"></progress>
      <button type="button" :disabled="!canFullscreen" @click="toggleFullscreen">
        <span aria-hidden="true">⛶</span> {{ isFullscreen ? '退出全屏' : '全屏' }}
      </button>
      <p v-if="fullscreenError" class="fullscreen-error" role="alert">{{ fullscreenError }}</p>
    </div>
  </section>
</template>

<script setup>
import { onMounted, onUnmounted, ref, watch } from 'vue'
import * as pdfjsLib from 'pdfjs-dist'
import pdfWorkerUrl from 'pdfjs-dist/build/pdf.worker.min.mjs?url'

pdfjsLib.GlobalWorkerOptions.workerSrc = pdfWorkerUrl
const pdfAssets = `${import.meta.env.BASE_URL}pdfjs/`

const props = defineProps({
  pdfUrl: { type: String, required: true }
})

const viewer = ref(null)
const screen = ref(null)
const canvas = ref(null)
const currentPage = ref(1)
const pageInput = ref(1)
const pageCount = ref(0)
const renderedPage = ref(0)
const pdfError = ref('')
const fullscreenError = ref('')
const canFullscreen = ref(false)
const isFullscreen = ref(false)

let loadingTask = null
let pdfDoc = null
let renderTask = null
let renderFrame = 0
let renderRevision = 0
let resizeObserver

async function loadPDF() {
  destroyPDF()
  currentPage.value = 1
  pageInput.value = 1
  pageCount.value = 0
  renderedPage.value = 0
  pdfError.value = ''

  let task = null
  try {
    task = pdfjsLib.getDocument({
      url: props.pdfUrl,
      cMapUrl: `${pdfAssets}cmaps/`,
      standardFontDataUrl: `${pdfAssets}standard_fonts/`,
      wasmUrl: `${pdfAssets}wasm/`
    })
    loadingTask = task
    const doc = await task.promise
    if (loadingTask !== task) return

    pdfDoc = doc
    pageCount.value = doc.numPages
    scheduleRender()
  } catch (error) {
    if (loadingTask !== task) return
    console.error('Failed to load slide PDF', error)
    pdfError.value = '加载演示文件失败，请重试。'
  }
}

function destroyPDF() {
  renderRevision++
  renderTask?.cancel()
  if (renderFrame) {
    cancelAnimationFrame(renderFrame)
    renderFrame = 0
  }

  const task = loadingTask
  pdfDoc = null
  loadingTask = null
  task?.destroy().catch(error => console.debug('Failed to close slide PDF', error))
}

function scheduleRender() {
  if (!pdfDoc || !canvas.value) return

  renderRevision++
  renderTask?.cancel()
  if (renderFrame) return
  renderFrame = requestAnimationFrame(() => {
    renderFrame = 0
    renderPage(renderRevision)
  })
}

async function renderPage(revision) {
  const doc = pdfDoc
  const number = currentPage.value
  let task
  try {
    const page = await doc.getPage(number)
    if (revision !== renderRevision) return

    // Wait for the previous task to release this canvas after cancellation.
    if (renderTask) await renderTask.promise.catch(() => {})
    if (revision !== renderRevision) return

    const output = canvas.value
    const { clientWidth, clientHeight } = screen.value
    if (!clientWidth || !clientHeight) return

    const original = page.getViewport({ scale: 1 })
    const scale = Math.min(clientWidth / original.width, clientHeight / original.height)
    const viewport = page.getViewport({ scale })
    const pixelRatio = window.devicePixelRatio || 1
    output.width = Math.max(1, Math.floor(viewport.width * pixelRatio))
    output.height = Math.max(1, Math.floor(viewport.height * pixelRatio))
    output.style.width = `${viewport.width}px`
    output.style.height = `${viewport.height}px`

    task = page.render({
      canvas: output,
      viewport,
      transform: [output.width / viewport.width, 0, 0, output.height / viewport.height, 0, 0]
    })
    renderTask = task
    await task.promise
    if (revision !== renderRevision) return

    renderedPage.value = number
    pdfError.value = ''
    for (const neighbor of [number - 1, number + 1]) {
      if (neighbor >= 1 && neighbor <= doc.numPages) {
        doc.getPage(neighbor).catch(() => {})
      }
    }
  } catch (error) {
    if (revision !== renderRevision || error.name === 'RenderingCancelledException') return
    console.error('Failed to render slide page', error)
    pdfError.value = '显示这一页失败，请重试。'
  } finally {
    if (renderTask === task) renderTask = null
  }
}

function retry() {
  if (!pdfDoc) return loadPDF()
  pdfError.value = ''
  scheduleRender()
}

function goToPage(number) {
  if (!pageCount.value || !Number.isInteger(number)) return
  const nextPage = Math.min(Math.max(number, 1), pageCount.value)
  pageInput.value = nextPage
  if (nextPage === currentPage.value) return

  currentPage.value = nextPage
  pdfError.value = ''
  scheduleRender()
}

function commitPage() {
  const number = Number(pageInput.value)
  if (pageInput.value === '' || !Number.isInteger(number)) {
    pageInput.value = currentPage.value
    return
  }
  goToPage(number)
}

function onFullscreenChange() {
  isFullscreen.value = document.fullscreenElement === viewer.value
  scheduleRender()
}

async function toggleFullscreen() {
  if (!canFullscreen.value) return
  const stage = viewer.value
  fullscreenError.value = ''
  try {
    if (document.fullscreenElement === stage) {
      await document.exitFullscreen()
    } else {
      await stage.requestFullscreen()
      stage.focus({ preventScroll: true })
    }
  } catch {
    fullscreenError.value = '全屏切换失败，请重试。'
  }
}

function onKeydown(event) {
  if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return
  const target = event.target
  const space = event.code === 'Space' || event.key === ' '
  if (target instanceof Element) {
    if (target.closest('input, textarea, select') || target.isContentEditable) return
    if (space && target.closest('button, a, [role="button"]')) return
  }

  if (event.key.toLowerCase() === 'f' && canFullscreen.value) {
    if (!event.repeat) toggleFullscreen()
  } else if (pageCount.value && ['ArrowLeft', 'ArrowUp'].includes(event.key)) {
    goToPage(currentPage.value - 1)
  } else if (pageCount.value && (space || ['ArrowRight', 'ArrowDown'].includes(event.key))) {
    goToPage(currentPage.value + 1)
  } else {
    return
  }
  event.preventDefault()
}

watch(() => props.pdfUrl, loadPDF, { immediate: true })

onMounted(() => {
  canFullscreen.value = Boolean(document.fullscreenEnabled && viewer.value.requestFullscreen)
  resizeObserver = new ResizeObserver(scheduleRender)
  resizeObserver.observe(screen.value)
  window.addEventListener('resize', scheduleRender)
  window.addEventListener('keydown', onKeydown)
  document.addEventListener('fullscreenchange', onFullscreenChange)
})

onUnmounted(() => {
  resizeObserver.disconnect()
  window.removeEventListener('resize', scheduleRender)
  window.removeEventListener('keydown', onKeydown)
  document.removeEventListener('fullscreenchange', onFullscreenChange)
  destroyPDF()
})

defineExpose({ canFullscreen, toggleFullscreen })
</script>

<style scoped>
.slide-viewer {
  display: grid;
  grid-template-rows: minmax(0, 1fr) auto;
  min-width: 0;
  color: #f8fafc;
  background: #0f172a;
  border: 4px solid #475569;
  box-shadow: 0 5px 0 #334155;
}

.slide-screen {
  position: relative;
  display: grid;
  place-items: center;
  min-height: 0;
  aspect-ratio: 16 / 9;
  overflow: hidden;
  background: #020617;
}

.slide-screen canvas {
  position: absolute;
  max-width: 100%;
  max-height: 100%;
}

.screen-status {
  padding: 1rem;
  color: #e2e8f0;
  text-align: center;
}

.screen-status button {
  margin-top: 0.65rem;
}

.slide-controls,
.page-controls,
.page-jump {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 0.5rem;
}

.slide-controls {
  gap: 0.6rem 1rem;
  padding: 0.75rem;
}

.slide-controls button,
.screen-status button,
.page-jump input {
  min-height: 2.25rem;
  padding: 0.3rem 0.6rem;
  border: 2px solid #64748b;
  color: #f8fafc;
  background: #1e293b;
  font: inherit;
  font-size: 0.85rem;
}

.slide-viewer button {
  cursor: pointer;
  white-space: nowrap;
}

.slide-viewer button:hover:not(:disabled) {
  background: #334155;
}

.slide-viewer button:disabled,
.page-jump input:disabled {
  opacity: 0.5;
  cursor: default;
}

.page-jump {
  flex-wrap: nowrap;
  font-size: 0.85rem;
}

.page-jump input {
  width: 3.1rem;
  appearance: textfield;
  text-align: center;
}

.page-jump input::-webkit-inner-spin-button,
.page-jump input::-webkit-outer-spin-button {
  appearance: none;
  margin: 0;
}

.slide-controls progress {
  flex: 1 1 6rem;
  max-width: 200px;
  min-width: 4rem;
  height: 0.65rem;
  accent-color: #60a5fa;
}

.fullscreen-error {
  flex-basis: 100%;
  color: #fecaca;
  font-size: 0.85rem;
  text-align: center;
}

.slide-viewer:fullscreen {
  width: 100%;
  height: 100%;
  border: 0;
  box-shadow: none;
}

.slide-viewer:fullscreen .slide-screen {
  aspect-ratio: auto;
}

@media (max-width: 480px) {
  .page-controls {
    flex-basis: 100%;
  }
}
</style>
