<template>
  <div class="slide-page">
    <Header />

    <main class="slide-main">
      <div class="slide-toolbar">
        <RouterLink class="toolbar-button" :to="{ name: 'SlidesList' }">
          <span aria-hidden="true">◀</span> 返回 Slides
        </RouterLink>
        <button
          v-if="slide"
          class="toolbar-button"
          type="button"
          :disabled="!viewer?.canFullscreen"
          @click="viewer.toggleFullscreen()"
        >
          <span aria-hidden="true">⛶</span> 全屏演示
        </button>
      </div>

      <p v-if="store.isLoadingSlide" class="detail-state" role="status">正在加载演示文稿…</p>
      <div v-else-if="store.detailError" class="detail-state" role="alert">
        <p>{{ store.detailError }}</p>
        <button type="button" class="toolbar-button" @click="loadSlide()">重试</button>
      </div>
      <article v-else-if="slide">
        <div class="slide-info">
          <h1>{{ slide.title }}</h1>
          <div class="slide-meta">
            <time v-if="slide.date" :datetime="slide.date">
              <span aria-hidden="true">📅</span> {{ dateFormat.format(new Date(slide.date)) }}
            </time>
            <span><span aria-hidden="true">🎞️</span> {{ slide.pageCount }} 页</span>
            <ul v-if="slide.tags?.length" class="slide-tags" aria-label="标签">
              <li v-for="tag in slide.tags" :key="tag">#{{ tag }}</li>
            </ul>
          </div>
          <p v-if="slide.summary" class="slide-summary">{{ slide.summary }}</p>
        </div>

        <SlideViewer ref="viewer" :pdf-url="slide.pdfUrl" />
      </article>
    </main>

    <Footer />
  </div>
</template>

<script setup>
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import Footer from '@/components/layout/Footer.vue'
import Header from '@/components/layout/Header.vue'
import SlideViewer from '@/components/slides/SlideViewer.vue'
import { useSlidesStore } from '@/stores/slides'

const route = useRoute()
const store = useSlidesStore()
const viewer = ref(null)
const slide = computed(() => store.currentSlide)
const dateFormat = new Intl.DateTimeFormat('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit' })

function loadSlide() {
  const slug = route.params.slug
  if (typeof slug === 'string') store.fetchSlide(slug)
}

watch(() => route.params.slug, loadSlide, { immediate: true })
onUnmounted(() => store.clearCurrentSlide())
</script>

<style scoped>
.slide-page {
  display: flex;
  flex-direction: column;
  min-height: 100vh;
  background: linear-gradient(180deg, #fff, #f8fafc 50%, #f1f5f9);
}

.slide-main {
  flex: 1;
  width: 100%;
  max-width: 1132px;
  margin: 0 auto;
  padding: 1.5rem 1rem 4rem;
}

.slide-toolbar {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 0.75rem;
  margin-bottom: 1.5rem;
}

.toolbar-button {
  display: inline-block;
  padding: 0.45rem 0.8rem;
  color: #334155;
  background: linear-gradient(180deg, #fff, #f8fafc);
  border: 3px solid #64748b;
  box-shadow: 0 3px 0 #475569;
  font-size: 0.875rem;
  font-weight: 600;
  cursor: pointer;
}

.toolbar-button:hover:not(:disabled) {
  background: #e2e8f0;
}

.toolbar-button:disabled {
  opacity: 0.5;
  cursor: default;
}

.slide-info {
  margin-bottom: 1rem;
  padding: 0 0 1rem;
  border-bottom: 4px dotted #94a3b8;
  color: #334155;
}

h1 {
  margin-bottom: 0.6rem;
  font-size: clamp(1.5rem, 4vw, 2.15rem);
  line-height: 1.35;
  overflow-wrap: anywhere;
}

.slide-meta,
.slide-tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.4rem 0.9rem;
  color: #475569;
  font-size: 0.875rem;
}

.slide-tags {
  gap: 0.4rem;
  list-style: none;
}

.slide-tags li {
  padding: 0.1rem 0.55rem;
  color: #065f46;
  background: #a7f3d0;
  border: 2px solid #047857;
  box-shadow: 0 2px 0 #065f46;
  font-size: 0.75rem;
  font-weight: 600;
  overflow-wrap: anywhere;
}

.slide-summary {
  margin-top: 0.85rem;
  overflow-wrap: anywhere;
}

.detail-state {
  padding: 3rem 0;
  color: #475569;
  text-align: center;
}

.detail-state button {
  margin-top: 0.75rem;
}
</style>
