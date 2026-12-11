<script setup lang="ts">
import {computed} from 'vue'
import {
  mdiArrowTopRight,
  mdiChevronRight,
  mdiMonitor,
  mdiPackageUp,
  mdiPlay,
  mdiPower,
  mdiRestart,
  mdiStop,
  mdiUpdate,
  mdiViewDashboardOutline,
  mdiWeatherNight,
  mdiWeatherSunny,
  mdiWeb,
} from '@mdi/js'
import {useAppearance} from './appearance'
import {Desktop} from './mygo'
import {openUpdateSignalKey, provideDesktopState} from './desktopState'
import brand from './brand.png'

const appearanceModes = {
  system: {label: '跟随系统', icon: mdiMonitor, next: 'light'},
  light: {label: '浅色', icon: mdiWeatherSunny, next: 'dark'},
  dark: {label: '深色', icon: mdiWeatherNight, next: 'system'},
} as const

const {appearance, setAppearance} = useAppearance()
const appearanceOption = computed(() => appearanceModes[appearance.value])
const {status, busy, working, notification, desktopVersion, progress, transfer, updateAvailable, latestVersion, act, cancelDownload} = provideDesktopState()
const labels: Record<string, string> = {
  stopped: '已停止', starting: '正在启动', running: '运行中', stopping: '正在停止', failed: '启动失败',
}
const stateLabel = computed(() => status.value ? labels[status.value.state] ?? '状态未知' : '正在连接')
const isRunning = computed(() => status.value?.state === 'running')
const canStart = computed(() => !working.value && ['stopped', 'failed'].includes(status.value?.state ?? ''))
const canRestart = computed(() => !working.value && status.value?.state === 'running')
const canStop = computed(() => !working.value && ['starting', 'running'].includes(status.value?.state ?? ''))
const canOpenWeb = computed(() => canRestart.value && Boolean(status.value?.url))

// 写入跨窗口信号并呼出主窗口，直达 ani-rss 更新确认弹窗。
function openMainUpdate() {
  return act(async () => {
    try {
      localStorage.setItem(openUpdateSignalKey, String(Date.now()))
    } catch {
      // 存储受限时降级为仅打开主窗口。
    }
    await Desktop.showMainWindow()
  })
}
</script>

<template>
  <main class="tray-panel" :class="status?.state" aria-label="ani-rss 快捷面板">
    <header class="tray-header">
      <img class="tray-logo" :src="brand" width="28" height="28" alt=""/>
      <div class="tray-title">
        <strong>ani-rss</strong>
        <span v-if="status?.version" class="version-tag">v{{ status.version }}</span>
      </div>
      <div class="header-actions">
        <button
            class="icon-btn"
            :title="`主题 · ${appearanceOption.label}`"
            :aria-label="`切换主题，当前为${appearanceOption.label}`"
            @click="setAppearance(appearanceOption.next)">
          <svg class="tray-svg" viewBox="0 0 24 24" aria-hidden="true"><path :d="appearanceOption.icon"/></svg>
        </button>
      </div>
    </header>

    <section class="service-card" :class="status?.state" aria-label="服务状态">
      <div class="service-meta">
        <span class="status-pill" :class="status?.state" role="status">
          <span class="status-dot"/>
          {{ stateLabel }}
        </span>
        <span class="service-url" :title="status?.url || ''">
          {{ isRunning && status?.url ? status.url.replace(/^https?:\/\//, '') : '本地订阅服务' }}
        </span>
      </div>

      <div class="service-actions" aria-label="服务操作">
        <button
            v-if="isRunning"
            class="primary-action is-web"
            :disabled="!canOpenWeb"
            @click="act(() => Desktop.openWeb('ui'))">
          <svg class="tray-svg" viewBox="0 0 24 24" aria-hidden="true"><path :d="mdiWeb"/></svg>
          <span>打开 Web UI</span>
          <svg class="tray-svg trailing-icon" viewBox="0 0 24 24" aria-hidden="true"><path :d="mdiArrowTopRight"/></svg>
        </button>
        <button
            v-else
            class="primary-action is-start"
            :disabled="!canStart"
            @click="act(Desktop.start)">
          <svg class="tray-svg" viewBox="0 0 24 24" aria-hidden="true"><path :d="mdiPlay"/></svg>
          <span>{{ status?.state === 'starting' ? '正在启动…' : status?.state === 'stopping' ? '正在停止…' : '启动服务' }}</span>
        </button>

        <button
            class="secondary-action is-restart"
            title="重启服务"
            aria-label="重启服务"
            :disabled="!canRestart"
            @click="act(Desktop.restart)">
          <svg class="tray-svg" viewBox="0 0 24 24" aria-hidden="true"><path :d="mdiRestart"/></svg>
        </button>
        <button
            class="secondary-action is-stop"
            title="停止服务"
            aria-label="停止服务"
            :disabled="!canStop"
            @click="act(Desktop.stop)">
          <svg class="tray-svg" viewBox="0 0 24 24" aria-hidden="true"><path :d="mdiStop"/></svg>
        </button>
      </div>
    </section>

    <div v-if="status?.operation" class="tray-progress" role="status">
      <div class="tray-progress-head">
        <span class="tray-progress-title">{{ status.operation }}</span>
        <span class="tray-progress-detail">
          <span v-if="transfer">{{ transfer }}</span>
          <span v-if="progress !== undefined">{{ Math.round(progress) }}%</span>
          <button v-if="status.cancelable" class="cancel-button" @click="cancelDownload">取消</button>
        </span>
      </div>
      <div class="progress-track">
        <div
            class="progress-fill"
            :class="{ indeterminate: progress === undefined }"
            :style="progress !== undefined ? { width: `${Math.min(100, Math.max(0, progress))}%` } : undefined"/>
      </div>
    </div>

    <p v-if="notification.open" class="tray-message" role="alert">{{ notification.message }}</p>
    <p v-else-if="status?.message" class="tray-message" role="alert">{{ status.message }}</p>

    <div class="menu-divider" aria-hidden="true"/>

    <nav class="menu-list" aria-label="桌面端操作">
      <button class="menu-row" @click="act(Desktop.showMainWindow)">
        <svg class="tray-svg row-icon" viewBox="0 0 24 24" aria-hidden="true"><path :d="mdiViewDashboardOutline"/></svg>
        <span class="row-label">主窗口</span>
        <svg class="tray-svg row-chevron" viewBox="0 0 24 24" aria-hidden="true"><path :d="mdiChevronRight"/></svg>
      </button>
      <button v-if="updateAvailable" class="menu-row is-update" @click="openMainUpdate">
        <svg class="tray-svg row-icon" viewBox="0 0 24 24" aria-hidden="true"><path :d="mdiPackageUp"/></svg>
        <span class="row-label">更新至 v{{ latestVersion }}</span>
        <span class="update-pill">新版本</span>
      </button>
      <button class="menu-row" :disabled="working" @click="act(Desktop.checkDesktopUpdate)">
        <svg class="tray-svg row-icon" viewBox="0 0 24 24" aria-hidden="true"><path :d="mdiUpdate"/></svg>
        <span class="row-label">检查更新</span>
        <span v-if="desktopVersion" class="row-hint">v{{ desktopVersion }}</span>
      </button>
    </nav>

    <div class="menu-divider" aria-hidden="true"/>

    <footer class="tray-footer">
      <span class="footer-status">{{ busy ? '正在处理…' : 'ani-rss-desktop' }}</span>
      <button class="quit-row" @click="act(Desktop.quitDesktop)">
        <svg class="tray-svg" viewBox="0 0 24 24" aria-hidden="true"><path :d="mdiPower"/></svg>
        <span>退出</span>
      </button>
    </footer>
  </main>
</template>
