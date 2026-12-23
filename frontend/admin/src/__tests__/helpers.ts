import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter, type RouteRecordRaw } from 'vue-router'

export const DummyPage = defineComponent({
  name: 'DummyPage',
  render: () => h('div', 'dummy page'),
})

export function makeAdminTestRouter(extraRoutes: RouteRecordRaw[] = []) {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'overview', component: DummyPage },
      { path: '/users', name: 'users', component: DummyPage },
      { path: '/users/:id', name: 'user-detail', component: DummyPage },
      { path: '/audit', name: 'audit', component: DummyPage },
      { path: '/account', name: 'account', component: DummyPage },
      { path: '/login', name: 'login', component: DummyPage },
      ...extraRoutes,
    ],
  })
}
