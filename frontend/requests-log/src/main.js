import { createApp } from 'vue'
import App from './App.vue'
import './styles.css'

const bootstrap = window.__REQUESTS_LOG_BOOTSTRAP__ || { sources: [] }

createApp(App, {
  sources: Array.isArray(bootstrap.sources) ? bootstrap.sources : [],
}).mount('#requests-log-app')
