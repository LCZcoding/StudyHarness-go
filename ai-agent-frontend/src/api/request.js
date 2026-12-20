import axios from 'axios'
import { openBrowserModel } from './browserKey.js'

const modelPosts = /^\/(?:study-guides\/analyze|quiz\/(?:generate|[^/]+\/(?:attempt|help))|review\/start|practice\/guide|annotations\/(?:ask|\d+\/(?:regenerate|reviews|correct))|knowledge-items(?:\/upload)?)$/
const defaultAdapter = axios.getAdapter(axios.defaults.adapter)

// Axios 实例：用于普通 REST 请求
// baseURL 固定 /api，配合 Vite dev proxy 转发到 http://localhost:8123
const request = axios.create({
  baseURL: '/api',
  timeout: 30000,
  // 后端识别身份靠 HttpSession（Cookie 里的 JSESSIONID）承载，必须让请求带上 Cookie。
  // dev 走 Vite proxy 时前后端同源，Cookie 本来就会带；一旦前端构建后部署到别的域，
  // 少了这一行就会全部 401。
  // 跨域带上token
  withCredentials: true,
  // 只给确实可能调用模型的接口连接通道，避免影响登录、查询等普通请求。
  async adapter(config) {
    const usesModel = config.method === 'post' && modelPosts.test(config.url)
    const browser = usesModel ? await openBrowserModel(config.signal) : null
    if (browser) config.headers.set('X-Study-Browser-Model', browser.id)
    try {
      return await defaultAdapter(config)
    } finally {
      browser?.close()
    }
  }
  // 不要在这里写死 Content-Type: application/json。
  // axios 的默认 transformRequest 判断到「头是 application/json + 数据是 FormData」时，
  // 会把 FormData 整个 JSON.stringify 掉（axios/lib/defaults/index.js），
  // 后端收到 application/json 就判定"不是 multipart 请求"，上传直接 400/500。
  // 普通对象请求 axios 会自己补 application/json，无需手工声明。
})

request.interceptors.response.use(
  (response) => response.data,
  (error) => {
    const status = error?.response?.status
    console.error('[request error]', Number.isInteger(status) ? status : 'network')
    return Promise.reject(error)
  }
)

export default request
