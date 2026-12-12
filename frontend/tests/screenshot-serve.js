import { createServer } from 'vite'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../', import.meta.url))
const mock = fileURLToPath(new URL('./mock-api.js', import.meta.url))
const server = await createServer({
  root,
  resolve: { alias: [
    { find: /^\.\.?\/lib\/api\.js$/, replacement: mock },
    { find: /^\.\/api\.js$/, replacement: mock },
    { find: /.*\/bindings\/thoughtcompass\/taskservice\.js$/, replacement: mock },
  ] },
  plugins: [{
    name: 'screenshot-seed',
    transformIndexHtml() {
      return [{ tag: 'script', attrs: { type: 'module', src: '/tests/screenshot-seed.js' }, injectTo: 'head-prepend' }]
    },
  }],
  server: { host: '127.0.0.1', port: 5175, strictPort: true },
})
await server.listen()
console.log('screenshot server on 5175')
