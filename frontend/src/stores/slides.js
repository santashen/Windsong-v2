import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { slidesApi } from '@/api'

export const useSlidesStore = defineStore('slides', () => {
  const slides = ref([])
  const currentSlide = ref(null)
  const selectedTag = ref(null)
  const allTags = ref([])
  const pagination = ref({ page: 1, pageSize: 12, total: 0, totalPages: 0 })
  const isLoading = ref(false)
  const isLoadingSlide = ref(false)
  const listError = ref('')
  const detailError = ref('')
  const hasActiveFilter = computed(() => selectedTag.value !== null)

  let listRequest
  let detailRequest

  async function fetchSlides() {
    listRequest?.abort()
    const request = new AbortController()
    listRequest = request
    isLoading.value = true
    listError.value = ''

    try {
      const { page, pageSize } = pagination.value
      const params = { page, pageSize }
      if (selectedTag.value) params.tag = selectedTag.value
      const { data } = await slidesApi.getSlides(params, request.signal)
      if (listRequest !== request) return

      slides.value = data.slides
      pagination.value = data.pagination
      const lastPage = Math.max(data.pagination.totalPages, 1)
      if (page > lastPage) {
        pagination.value.page = lastPage
        return fetchSlides()
      }
    } catch {
      if (listRequest === request) listError.value = '加载 Slides 失败，请重试。'
    } finally {
      if (listRequest === request) {
        listRequest = null
        isLoading.value = false
      }
    }
  }

  async function fetchTags() {
    try {
      const { data } = await slidesApi.getTags()
      allTags.value = data
    } catch (error) {
      console.warn('Failed to fetch slide tags', error)
    }
  }

  async function fetchSlide(slug) {
    clearCurrentSlide()
    const request = new AbortController()
    detailRequest = request
    isLoadingSlide.value = true

    try {
      const { data } = await slidesApi.getSlide(slug, request.signal)
      if (detailRequest === request) currentSlide.value = data
    } catch (error) {
      if (detailRequest === request) {
        detailError.value = error.response?.status === 404
          ? '未找到这份演示文稿。'
          : '加载演示文稿失败，请重试。'
      }
    } finally {
      if (detailRequest === request) {
        detailRequest = null
        isLoadingSlide.value = false
      }
    }
  }

  function setTagFilter(tag) {
    if (selectedTag.value === tag && pagination.value.page === 1 && !listError.value) return
    selectedTag.value = tag
    pagination.value.page = 1
    return fetchSlides()
  }

  function clearFilter() {
    return setTagFilter(null)
  }

  function setPage(page) {
    if (page === pagination.value.page || page < 1 || page > pagination.value.totalPages) return
    pagination.value.page = page
    return fetchSlides()
  }

  function clearCurrentSlide() {
    detailRequest?.abort()
    detailRequest = null
    currentSlide.value = null
    isLoadingSlide.value = false
    detailError.value = ''
  }

  return {
    slides,
    currentSlide,
    selectedTag,
    allTags,
    pagination,
    isLoading,
    isLoadingSlide,
    listError,
    detailError,
    hasActiveFilter,
    fetchSlides,
    fetchTags,
    fetchSlide,
    setTagFilter,
    clearFilter,
    setPage,
    clearCurrentSlide
  }
})
