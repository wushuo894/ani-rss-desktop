<script setup lang="ts">
import {computed, nextTick, onActivated, onDeactivated, ref, watch} from 'vue'
import {useDesktopState} from '../desktopState'
import {Desktop} from '../mygo'

interface ParsedLogLine {
  raw: string
  structured: boolean
  time?: string
  level?: string
  thread?: string
  logger?: string
  message?: string
  tone: string
}

const {act, notify} = useDesktopState()
const logQuery = ref<string | null>('')
const logs = ref('')
const logPanel = ref<HTMLElement>()
// 开启自动滚动时跟随新输出；用户向上翻阅时自动暂停。
const follow = ref(false)
const wrap = ref(false)
const refreshing = ref(false)
let timer: ReturnType<typeof setInterval> | undefined
let loading = false
let failed = false

const LOG_REGEX = /^(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2}(?:\.\d+)?)\s+(TRACE|DEBUG|INFO|WARN|ERROR)\s+(?:\[([^\]]+)]\s+)?([^\s-]+)\s+-\s*(.*)$/

function parseLine(raw: string): ParsedLogLine {
  const match = raw.match(LOG_REGEX)
  if (match) {
    const level = match[2]
    return {
      raw,
      structured: true,
      time: match[1],
      level,
      thread: match[3],
      logger: match[4],
      message: match[5],
      tone: level.toLowerCase(),
    }
  }
  let tone = 'plain'
  if (/\bERROR\b|Exception|Traceback|FATAL/i.test(raw)) tone = 'error'
  else if (/\bWARN\b/i.test(raw)) tone = 'warn'
  return {raw, structured: false, tone}
}

const filteredLines = computed(() => {
  if (!logs.value) return []
  const lines = logs.value.split('\n')
  const query = (logQuery.value ?? '').trim().toLowerCase()
  return query ? lines.filter(line => line.toLowerCase().includes(query)) : lines
})
const parsedLines = computed(() => filteredLines.value.map(parseLine))
const filteredLogs = computed(() => filteredLines.value.join('\n'))

// 滚动到最后一行，等待新内容渲染完成后再计算高度。
async function scrollToBottom() {
  await nextTick()
  const panel = logPanel.value
  if (panel) panel.scrollTop = panel.scrollHeight
}

// 开启跟随时若用户向上翻阅，自动取消跟随。
function onScroll() {
  const panel = logPanel.value
  if (follow.value && panel && panel.scrollHeight - panel.scrollTop - panel.clientHeight >= 24) {
    follow.value = false
  }
}

// 开启跟随时立即回到底部。
function toggleFollow() {
  follow.value = !follow.value
  if (follow.value) void scrollToBottom()
}

// 读取最近输出。内容未变化时不触发重绘；单次失败只提示一次并继续轮询。
async function refreshLogs(manual = false) {
  if (loading || (!manual && document.hidden)) return
  loading = true
  if (manual) refreshing.value = true
  try {
    const next = await Desktop.getLogs()
    if (next !== logs.value) logs.value = next
    failed = false
  } catch (error) {
    if (!failed || manual) notify(error instanceof Error ? error.message : String(error))
    failed = true
  } finally {
    loading = false
    refreshing.value = false
  }
}

// 手动刷新同时确保自动轮询处于运行状态。
function manualRefresh() {
  if (timer === undefined) timer = setInterval(refreshLogs, 800)
  void refreshLogs(true)
}

// 只清空桌面端缓存的输出，数据目录中的日志文件保持不变。
function clearLogs() {
  return act(async () => {
    await Desktop.clearLogs()
    logs.value = ''
  })
}

// 内容或筛选变化后，跟随模式下保持在最后一行。
watch(filteredLines, () => {
  if (follow.value) void scrollToBottom()
})

// 打开日志页时立即刷新并回到底部，离开时停止轮询。
onActivated(() => {
  timer = setInterval(refreshLogs, 800)
  void refreshLogs().then(scrollToBottom)
})
onDeactivated(() => {
  clearInterval(timer)
  timer = undefined
})
</script>

<template>
  <div class="page-content">
    <header class="page-header">
      <div>
        <h1>日志</h1>
        <p class="page-subtitle">实时查看桌面端托管进程的标准输出与错误流</p>
      </div>
      <span class="log-count-pill mono">{{ filteredLines.length }} 行</span>
    </header>
    <section class="panel log-shell">
      <div class="log-controls">
        <v-text-field
            v-model="logQuery"
            placeholder="搜索日志关键词…"
            prepend-inner-icon="mdi-magnify"
            clearable
            hide-details
            density="compact"
            variant="outlined"/>
        <div class="log-tools">
          <v-btn icon="mdi-refresh" variant="text" size="small" title="立即刷新" aria-label="立即刷新日志"
                 :loading="refreshing" @click="manualRefresh"/>
          <v-btn icon="mdi-chevron-double-down" size="small" :variant="follow ? 'tonal' : 'text'"
                 :color="follow ? 'primary' : undefined" :title="follow ? '自动滚动：开' : '自动滚动：关'"
                 :aria-pressed="follow" aria-label="自动滚动到最新日志" @click="toggleFollow"/>
          <v-btn icon="mdi-wrap" size="small" :variant="wrap ? 'tonal' : 'text'" :color="wrap ? 'primary' : undefined"
                 :title="wrap ? '自动换行：开' : '自动换行：关'" :aria-pressed="wrap" aria-label="自动换行"
                 @click="wrap = !wrap"/>
          <v-btn icon="mdi-delete-sweep-outline" variant="text" size="small" :disabled="!logs"
                 title="清空当前输出（不影响日志文件）" aria-label="清空当前输出" @click="clearLogs"/>
        </div>
        <v-btn variant="tonal" color="primary" prepend-icon="mdi-content-copy" :disabled="!filteredLogs"
               @click="act(() => Desktop.copyText(filteredLogs), '日志已复制')">
          复制
        </v-btn>
        <v-btn variant="text" prepend-icon="mdi-folder-open-outline" @click="act(Desktop.openLogDirectory)">
          打开目录
        </v-btn>
      </div>
      <!-- 按行独立渲染，避免 macOS WKWebView 中 <pre> 单文本节点追加内容时局部漏绘。 -->
      <div ref="logPanel" class="log-panel selectable-text" :class="{ wrap }" role="log" @scroll.passive="onScroll">
        <div v-if="parsedLines.length" class="log-lines">
          <div
              v-for="(item, index) in parsedLines"
              :key="index"
              class="log-line"
              :class="`is-${item.tone}`">
            <template v-if="item.structured">
              <span class="log-time">{{ item.time }}</span>
              <span class="log-level" :class="`is-${item.tone}`">{{ item.level }}</span>
              <span v-if="item.thread" class="log-thread">[{{ item.thread }}]</span>
              <span class="log-logger">{{ item.logger }}</span>
              <span class="log-msg">{{ item.message }}</span>
            </template>
            <template v-else>{{ item.raw || ' ' }}</template>
          </div>
        </div>
        <div v-else class="log-empty">{{ logQuery ? '未找到匹配的日志。' : '暂无进程输出。' }}</div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.log-count-pill {
  display: inline-flex;
  align-items: center;
  height: 24px;
  padding: 0 10px;
  border-radius: 999px;
  font-size: 11.5px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  color: var(--muted);
  background: var(--paper);
  border: 1px solid var(--line);
}

.log-shell {
  padding: 16px;
}

.log-shell :deep(.log-tools) {
  height: 40px;
  padding: 3px;
  box-sizing: border-box;
}

.log-shell :deep(.log-tools .v-btn) {
  width: 32px;
  height: 32px;
}

.log-shell :deep(.log-controls > .v-btn) {
  height: 40px;
}

.log-shell :deep(.log-panel) {
  padding: 0;
}

.log-lines {
  display: inline-block;
  min-width: 100%;
  padding: 8px 0;
  vertical-align: top;
}

.log-panel.wrap .log-lines {
  display: block;
  width: 100%;
}

.log-line {
  padding: 2px 16px 2px 13px;
  border-left: 3px solid transparent;
  border-radius: 0;
  line-height: 1.7;
  transition: background-color 0.12s ease;
}

.log-line:hover {
  background: var(--nav-hover);
}

.log-time {
  color: var(--muted);
  opacity: 0.78;
  margin-right: 8px;
  font-variant-numeric: tabular-nums;
}

.log-level {
  display: inline-block;
  min-width: 44px;
  padding: 0 5px;
  margin-right: 8px;
  border-radius: 4px;
  text-align: center;
  font-size: 10.5px;
  font-weight: 700;
  line-height: 17px;
  vertical-align: 1px;
}

.log-level.is-info {
  color: #409eff;
  background: rgba(64, 158, 255, 0.12);
}

.log-level.is-warn {
  color: #d97706;
  background: rgba(245, 158, 11, 0.14);
}

.log-level.is-error {
  color: #e11d48;
  background: rgba(245, 108, 108, 0.14);
}

.log-level.is-debug,
.log-level.is-trace {
  color: var(--muted);
  background: var(--settings-highlight);
}

:global(:root[data-appearance="dark"]) .log-level.is-warn {
  color: #fbbf24;
}

:global(:root[data-appearance="dark"]) .log-level.is-error {
  color: #f87171;
}

.log-thread {
  color: var(--muted);
  opacity: 0.72;
  margin-right: 8px;
}

.log-logger {
  color: color-mix(in srgb, var(--accent) 68%, var(--muted));
  margin-right: 8px;
}

.log-msg {
  color: var(--console-ink);
}

.log-line.is-warn {
  border-left-color: rgba(245, 158, 11, 0.75);
  background: rgba(245, 158, 11, 0.045);
}

.log-line.is-warn:hover {
  background: rgba(245, 158, 11, 0.09);
}

.log-line.is-error {
  border-left-color: rgba(245, 108, 108, 0.85);
  background: rgba(245, 108, 108, 0.07);
}

.log-line.is-error:hover {
  background: rgba(245, 108, 108, 0.12);
}

.log-empty {
  padding: 36px 12px;
  text-align: center;
  color: var(--muted);
}
</style>
