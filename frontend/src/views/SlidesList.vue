<template>
  <div class="slides-page">
    <Header />

    <main class="slides-main">
      <h1>Slides</h1>

      <BlogFilter v-if="store.allTags.length || store.hasActiveFilter" :store="store" />

      <p v-if="store.isLoading" class="list-state" role="status">正在加载 Slides…</p>
      <div v-else-if="store.listError" class="list-state" role="alert">
        <p>{{ store.listError }}</p>
        <button type="button" @click="store.fetchSlides()">重试</button>
      </div>
      <div v-else-if="!store.slides.length" class="list-state">
        <p>{{ store.hasActiveFilter ? '没有符合该标签的演示文稿。' : '暂无演示文稿。' }}</p>
        <button v-if="store.hasActiveFilter" type="button" @click="store.clearFilter()">清除筛选</button>
      </div>
      <template v-else>
        <div class="slides-grid">
          <SlideCard
            v-for="slide in store.slides"
            :key="slide.id"
            :slide="slide"
            @tag-click="store.setTagFilter"
          />
        </div>
        <BlogPagination :store="store" />
      </template>
    </main>

    <Footer />
  </div>
</template>

<script setup>
import { onMounted } from 'vue'
import BlogFilter from '@/components/blog/BlogFilter.vue'
import BlogPagination from '@/components/blog/BlogPagination.vue'
import Footer from '@/components/layout/Footer.vue'
import Header from '@/components/layout/Header.vue'
import SlideCard from '@/components/slides/SlideCard.vue'
import { useSlidesStore } from '@/stores/slides'

const store = useSlidesStore()

onMounted(() => {
  store.fetchSlides()
  store.fetchTags()
})
</script>

<style scoped>
.slides-page {
  display: flex;
  flex-direction: column;
  min-height: 100vh;
  background: linear-gradient(180deg, #fff, #f8fafc 50%, #f1f5f9);
}

.slides-main {
  flex: 1;
  width: 100%;
  max-width: 1132px;
  margin: 0 auto;
  padding: 2rem 1rem 4rem;
}

h1 {
  margin-bottom: 2rem;
  color: #334155;
  font-size: clamp(2rem, 5vw, 2.5rem);
  text-align: center;
}

.slides-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(300px, 100%), 1fr));
  gap: 1.5rem;
}

.list-state {
  padding: 3rem 1rem;
  color: #475569;
  text-align: center;
}

.list-state button {
  margin-top: 0.75rem;
  padding: 0.4rem 0.75rem;
  color: #334155;
  background: #f8fafc;
  border: 3px solid #64748b;
  box-shadow: 0 3px 0 #475569;
  font-weight: 600;
  cursor: pointer;
}
</style>
