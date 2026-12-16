<template>
  <div class="friends-layout">
    <AppTopBar v-if="isAuthenticated" />
    <main class="friends">
      <BackLink :to="isAuthenticated ? '/guide' : loginTarget" />
      <h1>友链</h1>
      <p v-if="loading" role="status">正在加载…</p>
      <p v-else-if="error" role="status">{{ error }}</p>
      <p v-else-if="!links.length">暂无友链。</p>
      <ul v-else>
        <li v-for="link in links" :key="link.url">
          <a :href="link.url" target="_blank" rel="noopener noreferrer">
            <span>
              <strong>{{ link.name }}</strong>
              <small>{{ link.host }}</small>
            </span>
            <span aria-hidden="true">↗</span>
          </a>
        </li>
      </ul>
    </main>
  </div>
</template>

<script setup>
import AppTopBar from '../components/AppTopBar.vue'
import BackLink from '../components/BackLink.vue'
import { isAuthenticated } from '../stores/auth.js'
import { useRouter } from 'vue-router'
import { onMounted, ref } from 'vue'
import { getFriendLinks } from '../api/site.js'

const previous = useRouter().options.history.state.back
const loginTarget = previous?.startsWith('/login?') ? previous : '/login'
const links = ref([])
const loading = ref(true)
const error = ref('')
onMounted(async () => {
  try {
    const configured = await getFriendLinks()
    links.value = configured.map(link => ({ ...link, host: new URL(link.url).hostname }))
  } catch {
    error.value = '友链暂时无法加载。'
  } finally {
    loading.value = false
  }
})
</script>

<style scoped>
.friends-layout { display: flex; flex-direction: column; height: 100%; }
.friends { flex: 1; min-height: 0; width: 100%; overflow: auto; max-width: 740px; margin: 0 auto; padding: clamp(24px, 7vw, 76px) 24px; }
h1 { margin: 24px 0; font-size: clamp(32px, 6vw, 48px); font-weight: 500; }
ul { list-style: none; margin: 0; padding: 0; border-top: 1px solid light-dark(#dfdfdb, #404550); }
li a { display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 20px 12px; border-bottom: 1px solid light-dark(#dfdfdb, #404550); color: inherit; text-decoration: none; }
li a:hover { background: light-dark(#f4f4f0, #262932); }
li strong, li small { display: block; overflow-wrap: anywhere; }
li small { margin-top: 4px; color: light-dark(#626360, #b8bfcc); }
</style>
