import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import './stores/theme.js'
import './styles/global.css'

createApp(App).use(router).mount('#app')
