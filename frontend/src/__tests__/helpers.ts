import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter, type RouteRecordRaw } from 'vue-router'

export const DummyPage = defineComponent({
  name: 'DummyPage',
  render: () => h('div', 'dummy page'),
})

export function makeUserTestRouter(extraRoutes: RouteRecordRaw[] = []) {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'dashboard', component: DummyPage },
      { path: '/files', name: 'files', component: DummyPage },
      { path: '/folders', name: 'folders', component: DummyPage },
      { path: '/activity', name: 'activity', component: DummyPage },
      { path: '/account', name: 'account', component: DummyPage },
      { path: '/setup', name: 'setup', component: DummyPage },
      { path: '/login', name: 'login', component: DummyPage },
      { path: '/recovery', name: 'recovery', component: DummyPage },
      { path: '/activate', name: 'activate', component: DummyPage },
      ...extraRoutes,
    ],
  })
}
