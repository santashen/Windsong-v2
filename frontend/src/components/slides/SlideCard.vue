<template>
  <article class="slide-card">
    <h2 class="card-title">
      <RouterLink class="card-link" :to="{ name: 'SlideDetail', params: { slug: slide.slug } }">
        {{ slide.title }}
      </RouterLink>
    </h2>
    <div class="pixel-divider" aria-hidden="true"></div>

    <p v-if="slide.summary" class="card-summary">{{ slide.summary }}</p>

    <div class="card-meta">
      <time v-if="slide.date" :datetime="slide.date">
        <span aria-hidden="true">📅</span> {{ formatDate(slide.date) }}
      </time>
      <span><span aria-hidden="true">🎞️</span> {{ slide.pageCount }} 页</span>
    </div>

    <div v-if="slide.tags?.length" class="card-tags">
      <button v-for="tag in slide.tags" :key="tag" type="button" @click="$emit('tag-click', tag)">
        #{{ tag }}
      </button>
    </div>

    <span class="card-indicator" aria-hidden="true">▶ 演示</span>
  </article>
</template>

<script setup>
defineProps({
  slide: { type: Object, required: true }
})

defineEmits(['tag-click'])

const dateFormat = new Intl.DateTimeFormat('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit' })

function formatDate(date) {
  return dateFormat.format(new Date(date))
}
</script>

<style scoped>
.slide-card {
  position: relative;
  min-width: 0;
  padding: 1rem 1.25rem 2.1rem;
  color: #334155;
  background: linear-gradient(180deg, #fff, #f8fafc);
  border: 4px solid #64748b;
  box-shadow: 0 4px 0 #475569, 0 6px 0 #4755694d;
  transition: transform 0.15s ease, box-shadow 0.15s ease;
}

.slide-card:hover,
.slide-card:focus-within {
  transform: translateY(-3px);
  box-shadow: 0 7px 0 #475569, 0 10px 0 #47556933;
}

.card-title {
  font-size: 1.1rem;
  line-height: 1.4;
  overflow-wrap: anywhere;
}

.card-link::after {
  position: absolute;
  inset: 0;
  content: '';
}

.pixel-divider {
  height: 4px;
  margin: 0.75rem 0;
  background: repeating-linear-gradient(90deg, #94a3b8 0 4px, transparent 4px 8px);
}

.card-summary {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  overflow: hidden;
  overflow-wrap: anywhere;
  margin-bottom: 0.75rem;
  font-size: 0.9rem;
}

.card-meta,
.card-tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem 1rem;
  font-size: 0.85rem;
  color: #475569;
}

.card-tags {
  gap: 0.5rem;
  margin-top: 0.75rem;
}

.card-tags button {
  position: relative;
  padding: 0.2rem 0.6rem;
  color: #065f46;
  background: linear-gradient(180deg, #a7f3d0, #6ee7b7);
  border: 2px solid #047857;
  box-shadow: 0 2px 0 #065f46;
  cursor: pointer;
  font-size: 0.75rem;
  font-weight: 600;
  overflow-wrap: anywhere;
}

.card-tags button:hover {
  background: #6ee7b7;
}

.card-indicator {
  position: absolute;
  right: 1rem;
  bottom: 0.5rem;
  color: #1d4ed8;
  font-size: 0.8rem;
  font-weight: 600;
  opacity: 0;
  pointer-events: none;
}

.slide-card:hover .card-indicator,
.slide-card:focus-within .card-indicator {
  opacity: 1;
}
</style>
