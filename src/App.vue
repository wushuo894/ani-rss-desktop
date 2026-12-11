<script setup lang="ts">
import {computed, onBeforeUnmount, ref, watch} from 'vue'
import {isMyGo, runtime} from 'mygo-runtime'
import {useAppearance} from './appearance'
import {provideDesktopState} from './desktopState'
import {Desktop} from './mygo'
import JdkView from './views/JdkView.vue'
import LogsView from './views/LogsView.vue'
import OverviewView from './views/OverviewView.vue'
import SettingsView from './views/SettingsView.vue'
import brand from './brand.png'

const appearanceModes = {
  system: {label: '跟随系统', icon: 'mdi-monitor', next: 'light'},
  light: {label: '浅色', icon: 'mdi-weather-sunny', next: 'dark'},
  dark: {label: '深色', icon: 'mdi-weather-night', next: 'system'},
} as const
const {appearance, dark, setAppearance} = useAppearance()
const appearanceOption = computed(() => appearanceModes[appearance.value])
// 只有 macOS 页面延伸到标题栏下方，并为原生窗口按钮预留空间。
const immersiveWindow = isMyGo() && runtime().platform === 'darwin'

const sections = [
  {id: 'overview', title: '概览', icon: 'mdi-view-dashboard-outline'},
  {id: 'logs', title: '日志', icon: 'mdi-text-box-outline'},
  {id: 'settings', title: '启动设置', icon: 'mdi-tune-variant'},
  {id: 'jdk', title: 'JDK 管理', icon: 'mdi-language-java'},
] as const

const stateLabels: Record<string, string> = {
  stopped: '已停止', starting: '启动中', running: '运行中', stopping: '停止中', failed: '启动失败',
}
const page = ref<(typeof sections)[number]['id']>('overview')
const {status, running, working, notification, settingsDirty, updateTrigger, updateAvailable, progress, transfer, act, cancelDownload} = provideDesktopState()
const stateLabel = computed(() => stateLabels[status.value?.state ?? 'stopped'])

watch(updateTrigger, () => {
  page.value = 'overview'
})

const toastIcons: Record<string, string> = {
  success: 'mdi-check-circle',
  error: 'mdi-alert-circle',
  warning: 'mdi-alert',
  info: 'mdi-information',
  primary: 'mdi-information',
}
const toastIcon = computed(() => toastIcons[notification.value.color] ?? 'mdi-information')
let toastTimer: ReturnType<typeof setTimeout> | undefined
const closeToast = () => {
  clearTimeout(toastTimer)
  notification.value.open = false
}
watch(() => [notification.value.open, notification.value.message, notification.value.color], ([open, , color]) => {
  clearTimeout(toastTimer)
  if (!open) return
  toastTimer = setTimeout(() => {
    notification.value.open = false
  }, color === 'error' ? 5200 : 3400)
})
onBeforeUnmount(() => clearTimeout(toastTimer))
</script>

<template>
  <v-app :theme="dark ? 'desktopDark' : 'desktop'"
         :class="{'immersive-window': immersiveWindow}">
    <!-- 透明拖动区延伸到原生窗口按钮下方，按钮由系统叠加，不由网页重绘。 -->
    <header v-if="immersiveWindow" class="window-titlebar" aria-label="窗口标题栏"/>
    <div class="desktop">
      <aside class="sidebar">
        <div class="brand">
          <img :src="brand" width="35" height="35" alt=""/>
          <span>ani-rss<small>Desktop</small></span>
        </div>
        <nav aria-label="主导航">
          <v-btn
              v-for="section in sections" :key="section.id" type="button" variant="text"
              :class="{ selected: page === section.id }" :aria-current="page === section.id ? 'page' : undefined"
              :prepend-icon="section.icon" :ripple="false"
              @click="page = section.id"
          >
            {{ section.title }}
            <template #append>
              <span v-if="section.id === 'settings' && settingsDirty" class="nav-dot" title="有未保存的更改" aria-label="有未保存的更改"></span>
              <span v-else-if="section.id === 'overview' && updateAvailable" class="nav-dot" title="有可用的 ani-rss 更新" aria-label="有可用的 ani-rss 更新"></span>
            </template>
          </v-btn>
        </nav>
        <div class="sidebar-bottom">
          <v-btn
              v-if="running"
              class="sidebar-web-btn"
              type="button"
              variant="text"
              block
              :ripple="false"
              prepend-icon="mdi-web"
              append-icon="mdi-arrow-top-right"
              :disabled="working"
              @click="act(() => Desktop.openWeb('ui'))">
            打开 Web UI
          </v-btn>
          <div class="sidebar-footer">
            <div class="app-status" :class="status?.state" role="status">
              <span class="status-dot" :class="status?.state"></span>
              {{ stateLabel }}
            </div>
            <v-btn class="appearance-button" type="button" variant="text" size="small" density="comfortable"
                   :icon="appearanceOption.icon" :title="`主题 · ${appearanceOption.label}`"
                   :aria-label="`切换主题，当前为${appearanceOption.label}`" @click="setAppearance(appearanceOption.next)"/>
          </div>
        </div>
      </aside>

      <main class="main">
        <!-- 保留打开过的页面，切换菜单时保留输入和滚动位置。 -->
        <KeepAlive>
          <OverviewView v-if="page === 'overview'" @show-jdks="page = 'jdk'"/>
          <LogsView v-else-if="page === 'logs'"/>
          <SettingsView v-else-if="page === 'settings'" @show-jdks="page = 'jdk'"/>
          <JdkView v-else/>
        </KeepAlive>
      </main>
    </div>

    <Transition name="op-dock">
      <div v-if="status?.operation" class="operation-dock" role="status">
        <div class="operation-head">
          <span class="operation-title">
            <v-icon icon="mdi-loading" size="16" class="operation-spin"/>
            <span>{{ status.operation }}</span>
          </span>
          <span class="operation-detail">
            <span v-if="transfer" class="mono">{{ transfer }}</span>
            <span v-if="progress !== undefined" class="mono operation-percent">{{ Math.round(progress) }}%</span>
            <v-btn v-if="status.cancelable" size="x-small" variant="tonal" color="primary" class="operation-cancel"
                   @click="cancelDownload">取消
            </v-btn>
          </span>
        </div>
        <v-progress-linear :model-value="progress" :indeterminate="progress === undefined" color="primary" height="4"
                           rounded/>
      </div>
    </Transition>

    <Transition name="toast-pill">
      <div
          v-if="notification.open"
          class="toast-pill"
          :class="`is-${notification.color || 'info'}`"
          role="status"
          @click="closeToast">
        <v-icon :icon="toastIcon" size="17" class="toast-icon"/>
        <span class="toast-text">{{ notification.message }}</span>
      </div>
    </Transition>
  </v-app>
</template>
