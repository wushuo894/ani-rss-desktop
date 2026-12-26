<script setup lang="ts">
import {computed, onActivated, onDeactivated, ref, watch} from 'vue'
import {useDesktopState} from '../desktopState'
import {Desktop, type Overview, type UpdateInfo} from '../mygo'

const emit = defineEmits<{ showJdks: [] }>()
const {status, busy, running, active, working, notify, act, updateTrigger, updateAvailable, latestVersion} = useDesktopState()
const overview = ref<Overview>()
const overviewError = ref('')
const updateInfo = ref<UpdateInfo>()
const showUpdate = ref(false)
let handledUpdateTrigger = updateTrigger.value
let timer: ReturnType<typeof setInterval> | undefined
let visible = false
let readingOverview = false

const stateMeta: Record<string, { label: string; tone: string }> = {
  stopped: {label: '已停止', tone: 'stopped'},
  starting: {label: '启动中', tone: 'pending'},
  running: {label: '运行中', tone: 'running'},
  stopping: {label: '停止中', tone: 'pending'},
  failed: {label: '启动失败', tone: 'failed'},
}

const taskLabels: Record<string, string> = {
  downloading: '下载中', forcedDL: '强制下载', stalledDL: '等待连接', queuedDL: '排队中',
  metaDL: '获取元数据', forcedMetaDL: '获取元数据', checkingDL: '校验中', allocating: '分配空间',
  pausedDL: '已暂停', stoppedDL: '已停止', error: '下载错误', missingFiles: '文件缺失',
}

const completedStates = new Set([
  'uploading', 'stalledUP', 'forcedUP', 'queuedUP', 'stoppedUP', 'pausedUP', 'checkingUP',
])

const currentState = computed(() => stateMeta[status.value?.state ?? 'stopped'] ?? stateMeta.stopped)
const tasks = computed(() => (overview.value?.downloads ?? []).filter(task => task.progress < 100 && !completedStates.has(task.state)))

function taskTone(state: string): string {
  if (state === 'downloading' || state === 'forcedDL') return 'is-active'
  if (state === 'error' || state === 'missingFiles') return 'is-error'
  if (state === 'stalledDL' || state === 'queuedDL' || state === 'metaDL' || state === 'forcedMetaDL') return 'is-warn'
  return 'is-muted'
}

// 读取后台指标，并丢弃实例在请求期间停止时返回的旧数据。
async function refreshOverview() {
  if (!running.value || !visible || document.hidden || readingOverview) return
  readingOverview = true
  const url = status.value?.url
  try {
    const result = await Desktop.getOverview()
    if (running.value && url === status.value?.url) {
      overview.value = result
      overviewError.value = ''
    }
  } catch (error) {
    if (running.value && url === status.value?.url) {
      overview.value = undefined
      overviewError.value = error instanceof Error ? error.message : String(error)
    }
  } finally {
    readingOverview = false
  }
}

// 获取最新版本，只有发行版可安装时才打开确认窗口。
function checkUpdate() {
  return act(async () => {
    updateInfo.value = await Desktop.checkUpdate()
    if (updateInfo.value.available) showUpdate.value = true
    else notify('已使用最新版本', 'success')
  })
}

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

function formatInlineMarkdown(raw: string): string {
  return escapeHtml(raw)
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/~~([^~]+)~~/g, '<del>$1</del>')
    .replace(/\[([^\]]+)\]\((https?:\/\/[^)]+)\)/g, '<span class="note-link">$1</span>')
}

const formattedUpdateNotes = computed(() => {
  const raw = updateInfo.value?.notes?.trim()
  if (!raw) return ''
  const lines = raw.replace(/\r\n?/g, '\n').split('\n')
  const blocks: string[] = []
  let listType: 'ul' | 'ol' | null = null
  const closeList = () => {
    if (listType) {
      blocks.push(`</${listType}>`)
      listType = null
    }
  }
  for (const line of lines) {
    const trimmed = line.trim()
    if (!trimmed) {
      closeList()
      continue
    }
    const heading = trimmed.match(/^#{1,6}\s+(.+)$/)
    if (heading) {
      closeList()
      blocks.push(`<h4>${formatInlineMarkdown(heading[1])}</h4>`)
      continue
    }
    const ul = trimmed.match(/^[-*•]\s+(.+)$/)
    if (ul) {
      if (listType !== 'ul') {
        closeList()
        blocks.push('<ul>')
        listType = 'ul'
      }
      blocks.push(`<li>${formatInlineMarkdown(ul[1])}</li>`)
      continue
    }
    const ol = trimmed.match(/^\d+\.\s+(.+)$/)
    if (ol) {
      if (listType !== 'ol') {
        closeList()
        blocks.push('<ol>')
        listType = 'ol'
      }
      blocks.push(`<li>${formatInlineMarkdown(ol[1])}</li>`)
      continue
    }
    closeList()
    blocks.push(`<p>${formatInlineMarkdown(trimmed)}</p>`)
  }
  closeList()
  return blocks.join('')
})

const updatePublishedDate = computed(() => {
  const iso = updateInfo.value?.publishedAt
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  const y = date.getFullYear()
  const m = String(date.getMonth() + 1).padStart(2, '0')
  const d = String(date.getDate()).padStart(2, '0')
  return `${y}-${m}-${d}`
})

// 启动前读取最新的 JDK 选用状态。
function startService() {
  return act(async () => {
    const [settings, jdks] = await Promise.all([Desktop.getSettings(), Desktop.getJDKs()])
    if (!jdks?.some(jdk => jdk.id === settings.jdkId && jdk.usable)) {
      emit('showJdks')
      notify('先下载或添加一个可用的 JDK')
      return
    }
    await Desktop.start()
  })
}

function consumeUpdateTrigger() {
  if (updateTrigger.value === handledUpdateTrigger) return
  handledUpdateTrigger = updateTrigger.value
  if (!working.value) void checkUpdate()
}

watch(updateTrigger, () => {
  if (visible) consumeUpdateTrigger()
})
watch(running, (ready) => {
  if (ready) {
    void refreshOverview()
  } else {
    overview.value = undefined
    overviewError.value = ''
  }
})
onActivated(() => {
  visible = true
  void refreshOverview()
  timer = setInterval(refreshOverview, 7000)
  consumeUpdateTrigger()
})
onDeactivated(() => {
  visible = false
  clearInterval(timer)
  showUpdate.value = false
})
</script>

<template>
  <div class="page-content">
    <header class="page-header">
      <div>
        <h1>概览</h1>
        <p class="page-subtitle">本地服务运行状态与实时下载队列</p>
      </div>
    </header>

    <section class="panel service-panel" :class="`is-${currentState.tone}`">
      <div class="service-top">
        <div class="service-heading">
          <div class="service-icon" :class="`is-${currentState.tone}`">
            <v-icon icon="mdi-server-outline" size="24"/>
          </div>
          <div class="service-identity">
            <div class="service-title-row">
              <h2>ani-rss 服务</h2>
              <span v-if="status?.version" class="service-version mono">v{{ status.version }}</span>
            </div>
            <div class="service-meta">
              <button
                  v-if="running && status?.url"
                  type="button"
                  class="service-url mono"
                  title="点击复制服务地址"
                  aria-label="复制服务地址"
                  @click="act(() => Desktop.copyText(status!.url), '服务地址已复制')">
                <span>{{ status.url }}</span>
                <v-icon icon="mdi-content-copy" size="13"/>
              </button>
              <span v-else-if="!status?.version" class="muted">尚未安装服务核心，请先检查更新下载</span>
              <span v-else class="muted">点击下方「启动」运行本地订阅服务</span>
            </div>
          </div>
        </div>
        <span class="service-state-pill" :class="`is-${currentState.tone}`">
          <span class="pill-dot"/>
          {{ currentState.label }}
        </span>
      </div>

      <v-alert v-if="status?.message" color="error" variant="tonal" density="compact" class="mt-4">
        {{ status.message }}
      </v-alert>
      <v-alert v-else-if="updateAvailable" color="primary" variant="tonal" density="compact" class="mt-4">
        发现 ani-rss 新版 v{{ latestVersion }}，点击「检查更新」即可下载安装。
      </v-alert>

      <div class="controls">
        <v-btn
            v-if="running"
            color="primary"
            variant="flat"
            append-icon="mdi-open-in-new"
            :disabled="working"
            @click="act(() => Desktop.openWeb('ui'))">
          打开 Web UI
        </v-btn>
        <v-btn v-else color="primary" variant="flat" prepend-icon="mdi-play" :disabled="active || working" @click="startService">
          启动
        </v-btn>
        <v-btn variant="tonal" prepend-icon="mdi-restart" :disabled="!running || working" @click="act(Desktop.restart)">
          重启
        </v-btn>
        <v-btn variant="tonal" color="error" prepend-icon="mdi-stop" :disabled="!active || working" @click="act(Desktop.stop)">
          停止
        </v-btn>
        <v-spacer/>
        <v-btn variant="tonal" color="primary" prepend-icon="mdi-update" :disabled="working" @click="checkUpdate">
          检查更新
          <template v-if="updateAvailable" #append>
            <span class="nav-dot" title="有可用的 ani-rss 更新" aria-label="有可用的 ani-rss 更新"></span>
          </template>
        </v-btn>
      </div>
    </section>

    <div class="kpi-grid">
      <div class="panel kpi-card is-primary">
        <div class="kpi-top">
          <span class="kpi-label">活跃订阅</span>
          <span class="kpi-icon is-primary">
            <v-icon icon="mdi-rss" size="18"/>
          </span>
        </div>
        <div class="kpi-value">
          {{ running && overview && !overview.subscriptionError ? overview.subscriptions : '—' }}
        </div>
        <div class="kpi-sub">
          {{ running ? (overview?.subscriptionError ? '读取异常' : 'RSS 自动追更监控中') : '服务未运行' }}
        </div>
      </div>

      <div class="panel kpi-card is-emerald">
        <div class="kpi-top">
          <span class="kpi-label">进行中下载</span>
          <span class="kpi-icon is-emerald">
            <v-icon icon="mdi-download-outline" size="18"/>
          </span>
        </div>
        <div class="kpi-value">
          {{ running && overview && !overview.downloadError ? tasks.length : '—' }}
        </div>
        <div class="kpi-sub">
          {{ running ? (overview?.downloadError ? '下载器未就绪' : (tasks.length ? '正在同步下载队列' : '当前队列空闲')) : '服务未运行' }}
        </div>
      </div>
    </div>

    <section class="panel">
      <div class="panel-heading">
        <div class="heading-title-group">
          <h2>下载概览</h2>
          <span v-if="running && tasks.length" class="count-pill">{{ tasks.length }} 项</span>
        </div>
        <v-btn
            v-if="running"
            icon="mdi-refresh"
            variant="text"
            size="small"
            aria-label="刷新下载状态"
            @click="refreshOverview"/>
      </div>

      <div v-if="!running" class="empty-state">
        <span class="empty-icon"><v-icon icon="mdi-power-plug-off-outline" size="22"/></span>
        <div class="empty-title">服务尚未启动</div>
        <div class="empty-desc">启动 ani-rss 服务后，此处将实时显示正在下载的任务进度</div>
      </div>
      <div v-else-if="overviewError || overview?.downloadError" class="empty-state">
        <span class="empty-icon is-warn"><v-icon icon="mdi-alert-circle-outline" size="22"/></span>
        <div class="empty-title">无法获取下载列表</div>
        <div class="empty-desc">{{ overviewError || overview?.downloadError }}</div>
      </div>
      <div v-else-if="!overview" class="empty-state">
        <div class="empty-desc">正在读取下载任务…</div>
      </div>
      <div v-else-if="!tasks.length" class="empty-state">
        <span class="empty-icon is-success"><v-icon icon="mdi-check-circle-outline" size="22"/></span>
        <div class="empty-title">暂无进行中的下载任务</div>
        <div class="empty-desc">所有队列均已完成或处于空闲状态</div>
      </div>

      <div v-else class="task-list">
        <div v-for="task in tasks" :key="task.id" class="task-card">
          <div class="task-card-top">
            <div class="task-name" :title="task.name">{{ task.name }}</div>
            <div class="task-badges">
              <span class="task-state-pill" :class="taskTone(task.state)">
                {{ taskLabels[task.state] ?? task.state }}
              </span>
              <span class="task-size mono">{{ task.formatSize }}</span>
            </div>
          </div>
          <div class="task-progress-row">
            <div class="task-progress-track">
              <div
                  class="task-progress-fill"
                  :class="taskTone(task.state)"
                  :style="{ width: `${Math.min(100, Math.max(0, task.progress))}%` }"/>
            </div>
            <span class="task-pct mono">{{ task.progress }}%</span>
          </div>
        </div>
      </div>

      <p v-if="overview?.subscriptionError" class="form-note">{{ overview.subscriptionError }}</p>
    </section>
  </div>

  <v-dialog v-model="showUpdate" :persistent="busy" max-width="500">
    <v-card v-if="updateInfo" class="dialog-card update-dialog">
      <div class="update-dialog-header">
        <span class="update-dialog-icon">
          <v-icon icon="mdi-update" size="20"/>
        </span>
        <div class="update-dialog-title">
          <h3>{{ updateInfo.current ? '更新 ani-rss' : '安装 ani-rss' }}</h3>
          <div class="update-version-row">
            <span v-if="updateInfo.current" class="update-ver mono">v{{ updateInfo.current }}</span>
            <v-icon v-if="updateInfo.current" icon="mdi-arrow-right" size="13" class="update-arrow"/>
            <span class="update-ver is-latest mono">v{{ updateInfo.latest }}</span>
            <span v-if="updatePublishedDate" class="update-date mono">{{ updatePublishedDate }}</span>
          </div>
        </div>
        <v-btn icon="mdi-close" variant="text" size="small" density="comfortable" :disabled="busy"
               aria-label="关闭" @click="showUpdate = false"/>
      </div>

      <div class="update-dialog-body">
        <div v-if="formattedUpdateNotes" class="update-notes selectable-text" v-html="formattedUpdateNotes"/>
        <div v-else class="update-notes-empty">暂无更新说明</div>
        <div v-if="running" class="update-restart-tip">
          <v-icon icon="mdi-information-outline" size="14"/>
          <span>下载并校验完成后将自动重启服务</span>
        </div>
      </div>

      <div class="update-dialog-footer">
        <v-btn variant="text" :disabled="busy" @click="showUpdate = false">取消</v-btn>
        <v-btn color="primary" variant="flat" prepend-icon="mdi-download"
               @click="showUpdate = false; act(Desktop.update, 'ani-rss 已更新')">
          下载安装
        </v-btn>
      </div>
    </v-card>
  </v-dialog>
</template>

<style scoped>
.service-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
}

.service-identity {
  display: grid;
  min-width: 0;
  flex: 1;
}

.service-title-row {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 8px;
}

.service-version {
  font-size: 12px;
  font-weight: 560;
  color: var(--muted);
  opacity: 0.85;
}

.service-state-pill {
  display: inline-flex;
  align-items: center;
  flex: none;
  gap: 7px;
  height: 26px;
  padding: 0 11px;
  border-radius: 999px;
  font-size: 12px;
  line-height: 1;
  font-weight: 620;
  color: var(--muted);
  background: var(--settings-highlight);
  border: 1px solid var(--line);
}

.service-state-pill.is-running {
  color: var(--running);
  background: var(--running-soft);
  border-color: color-mix(in srgb, var(--running) 30%, transparent);
}

.service-state-pill.is-pending {
  color: #f59e0b;
  background: rgba(245, 158, 11, 0.14);
  border-color: rgba(245, 158, 11, 0.28);
}

.service-state-pill.is-failed {
  color: #f87171;
  background: rgba(248, 113, 113, 0.14);
  border-color: rgba(248, 113, 113, 0.28);
}

.pill-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}

.version-pill {
  display: inline-flex;
  align-items: center;
  height: 20px;
  padding: 0 7px;
  border-radius: 999px;
  font-size: 11px;
  line-height: 1;
  font-weight: 600;
  color: var(--accent);
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
}

.kpi-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.kpi-card {
  position: relative;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 16px 20px;
  transition: transform 0.16s ease, border-color 0.16s ease;
}

.kpi-card:hover {
  transform: translateY(-1px);
  border-color: var(--line-strong);
}

.kpi-card.is-primary {
  background:
      radial-gradient(220px circle at 100% 0%, color-mix(in srgb, var(--accent) 12%, transparent), transparent 70%),
      var(--paper);
}

.kpi-card.is-emerald {
  background:
      radial-gradient(220px circle at 100% 0%, rgba(52, 211, 153, 0.12), transparent 70%),
      var(--paper);
}

.kpi-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.kpi-label {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--muted);
}

.kpi-icon {
  width: 32px;
  height: 32px;
  border-radius: 9px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.kpi-icon.is-primary {
  color: var(--accent);
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
}

.kpi-icon.is-emerald {
  color: var(--running);
  background: var(--running-soft);
  border: 1px solid color-mix(in srgb, var(--running) 28%, transparent);
}

.kpi-value {
  font-size: 30px;
  font-weight: 760;
  line-height: 1.1;
  letter-spacing: -0.025em;
  font-variant-numeric: tabular-nums;
  color: var(--ink);
}

.kpi-sub {
  font-size: 11.5px;
  color: var(--muted);
}

.heading-title-group {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.count-pill {
  display: inline-flex;
  align-items: center;
  height: 20px;
  padding: 0 8px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  color: var(--muted);
  background: var(--settings-highlight);
  border: 1px solid var(--line);
}

.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 28px 16px 24px;
  text-align: center;
}

.empty-icon {
  width: 42px;
  height: 42px;
  border-radius: 12px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--muted);
  background: var(--settings-highlight);
  border: 1px solid var(--line);
  margin-bottom: 2px;
}

.empty-icon.is-success {
  color: var(--running);
  background: var(--running-soft);
  border-color: color-mix(in srgb, var(--running) 26%, transparent);
}

.empty-icon.is-warn {
  color: #f59e0b;
  background: rgba(245, 158, 11, 0.12);
  border-color: rgba(245, 158, 11, 0.25);
}

.empty-title {
  font-size: 13.5px;
  font-weight: 650;
  color: var(--ink);
}

.empty-desc {
  font-size: 12px;
  color: var(--muted);
}

.task-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.task-card {
  display: flex;
  flex-direction: column;
  gap: 9px;
  padding: 12px 14px;
  border-radius: 11px;
  border: 1px solid var(--line);
  background: var(--settings-highlight);
  transition: border-color 0.16s ease;
}

.task-card:hover {
  border-color: var(--line-strong);
}

.task-card-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.task-name {
  min-width: 0;
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 13px;
  font-weight: 600;
  color: var(--ink);
}

.task-badges {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.task-state-pill {
  display: inline-flex;
  align-items: center;
  height: 20px;
  padding: 0 8px;
  border-radius: 6px;
  font-size: 11px;
  font-weight: 600;
  color: var(--muted);
  background: var(--paper-solid);
  border: 1px solid var(--line);
}

.task-state-pill.is-active {
  color: var(--accent);
  background: var(--accent-soft);
  border-color: var(--accent-border);
}

.task-state-pill.is-warn {
  color: #f59e0b;
  background: rgba(245, 158, 11, 0.14);
  border-color: rgba(245, 158, 11, 0.28);
}

.task-state-pill.is-error {
  color: #f87171;
  background: rgba(248, 113, 113, 0.14);
  border-color: rgba(248, 113, 113, 0.28);
}

.task-size {
  font-size: 11.5px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}

.task-progress-row {
  display: flex;
  align-items: center;
  gap: 10px;
}

.task-progress-track {
  flex: 1;
  height: 5px;
  border-radius: 999px;
  background: var(--line);
  overflow: hidden;
}

.task-progress-fill {
  height: 100%;
  border-radius: 999px;
  background: var(--accent);
  transition: width 0.25s ease;
}

.task-progress-fill.is-warn {
  background: #f59e0b;
}

.task-progress-fill.is-error {
  background: #f87171;
}

.task-pct {
  width: 40px;
  text-align: right;
  font-size: 11.5px;
  font-weight: 650;
  font-variant-numeric: tabular-nums;
  color: var(--ink);
}

@media (max-width: 730px) {
  .kpi-grid {
    grid-template-columns: 1fr;
  }
}

.update-dialog {
  overflow: hidden;
}

.update-dialog-header {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 18px 18px 14px 20px;
  border-bottom: 1px solid var(--line);
}

.update-dialog-icon {
  flex: none;
  width: 38px;
  height: 38px;
  border-radius: 11px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--accent);
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
}

.update-dialog-title {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.update-dialog-title h3 {
  margin: 0;
  font-size: 15.5px;
  font-weight: 680;
  line-height: 1.25;
  color: var(--ink);
}

.update-version-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.update-ver {
  font-size: 12px;
  font-weight: 560;
  color: var(--muted);
}

.update-ver.is-latest {
  padding: 1px 7px;
  border-radius: 999px;
  font-size: 11.5px;
  font-weight: 620;
  color: var(--accent);
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
}

.update-arrow {
  color: var(--muted);
  opacity: 0.7;
}

.update-date {
  margin-left: 2px;
  font-size: 11.5px;
  color: var(--muted);
  opacity: 0.78;
}

.update-dialog-body {
  padding: 16px 20px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.update-notes {
  max-height: 240px;
  overflow-y: auto;
  scrollbar-width: none;
  padding: 12px 14px;
  border-radius: 11px;
  border: 1px solid var(--line);
  background: var(--settings-highlight);
  font-size: 13px;
  line-height: 1.65;
  color: var(--ink);
}

.update-notes::-webkit-scrollbar {
  display: none;
}

.update-notes :deep(h4) {
  margin: 10px 0 6px;
  font-size: 13px;
  font-weight: 650;
  color: var(--ink);
}

.update-notes :deep(h4:first-child) {
  margin-top: 0;
}

.update-notes :deep(p) {
  margin: 0 0 6px;
}

.update-notes :deep(p:last-child) {
  margin-bottom: 0;
}

.update-notes :deep(ul),
.update-notes :deep(ol) {
  margin: 0 0 6px;
  padding-left: 18px;
}

.update-notes :deep(ul:last-child),
.update-notes :deep(ol:last-child) {
  margin-bottom: 0;
}

.update-notes :deep(li) {
  margin: 3px 0;
}

.update-notes :deep(code) {
  padding: 1px 5px;
  border-radius: 5px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  background: var(--paper-solid);
  border: 1px solid var(--line);
}

.update-notes :deep(.note-link) {
  color: var(--accent);
}

.update-notes-empty {
  padding: 14px;
  border-radius: 11px;
  border: 1px dashed var(--line);
  text-align: center;
  font-size: 12.5px;
  color: var(--muted);
}

.update-restart-tip {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--muted);
}

.update-dialog-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 18px 16px;
  border-top: 1px solid var(--line);
}
</style>
