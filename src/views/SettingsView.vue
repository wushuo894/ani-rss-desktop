<script setup lang="ts">
import {computed, onActivated, onDeactivated, ref, watchEffect} from 'vue'
import {useDesktopState} from '../desktopState'
import {Desktop, type JDK, type Settings} from '../mygo'

const emit = defineEmits<{ showJdks: [] }>()
const {status, busy, running, active, working, settingsDirty, desktopVersion, notify, act} = useDesktopState()
const settings = ref<Settings>()
const selectedJava = ref<JDK>()
const extraArgs = ref('')
type ProxyMode = 'system' | 'http' | 'socks5'
const proxyMode = ref<ProxyMode>('system')
const proxyScheme = ref<'http' | 'https' | 'socks5' | 'socks5h'>('http')
const proxyHost = ref('127.0.0.1')
const proxyPort = ref<number | null>(7890)
const proxyAuth = ref('')
const autoStart = ref(false)

const proxyModeOptions: { id: ProxyMode; label: string; desc: string }[] = [
  {id: 'system', label: '跟随系统', desc: '沿用环境变量'},
  {id: 'http', label: 'HTTP 代理', desc: 'HTTP / HTTPS'},
  {id: 'socks5', label: 'SOCKS5', desc: 'SOCKS5 / 5h'},
]

const proxySchemeItems = computed(() =>
  proxyMode.value === 'socks5'
    ? [{title: 'socks5://', value: 'socks5'}, {title: 'socks5h://', value: 'socks5h'}]
    : [{title: 'http://', value: 'http'}, {title: 'https://', value: 'https'}],
)

const proxyPresets = computed(() =>
  proxyMode.value === 'socks5'
    ? [
        {label: '7890', host: '127.0.0.1', port: 7890},
        {label: '7897', host: '127.0.0.1', port: 7897},
        {label: '1080', host: '127.0.0.1', port: 1080},
        {label: '10808', host: '127.0.0.1', port: 10808},
      ]
    : [
        {label: '7890', host: '127.0.0.1', port: 7890},
        {label: '7897', host: '127.0.0.1', port: 7897},
        {label: '10809', host: '127.0.0.1', port: 10809},
        {label: '8080', host: '127.0.0.1', port: 8080},
      ],
)

function switchProxyMode(mode: ProxyMode) {
  proxyMode.value = mode
  if (mode === 'http' && proxyScheme.value !== 'http' && proxyScheme.value !== 'https') {
    proxyScheme.value = 'http'
  } else if (mode === 'socks5' && proxyScheme.value !== 'socks5' && proxyScheme.value !== 'socks5h') {
    proxyScheme.value = 'socks5'
  }
  if (mode !== 'system' && !proxyHost.value.trim()) {
    proxyHost.value = '127.0.0.1'
  }
  if (mode !== 'system' && !proxyPort.value) {
    proxyPort.value = mode === 'socks5' ? 1080 : 7890
  }
}

function applyProxyPreset(host: string, port: number) {
  proxyHost.value = host
  proxyPort.value = port
}

// 将后端保存的代理 URL 拆解到表单状态，空字符串表示跟随系统。
function parseProxyToForm(raw?: string) {
  const value = (raw ?? '').trim()
  proxyAuth.value = ''
  if (!value) {
    proxyMode.value = 'system'
    proxyScheme.value = 'http'
    proxyHost.value = '127.0.0.1'
    proxyPort.value = 7890
    return
  }
  try {
    const parsed = new URL(value)
    const scheme = parsed.protocol.replace(':', '').toLowerCase()
    if (scheme === 'socks5' || scheme === 'socks5h') {
      proxyMode.value = 'socks5'
      proxyScheme.value = scheme
    } else {
      proxyMode.value = 'http'
      proxyScheme.value = scheme === 'https' ? 'https' : 'http'
    }
    proxyHost.value = parsed.hostname.replace(/^\[|]$/g, '') || '127.0.0.1'
    proxyPort.value = parsed.port ? Number(parsed.port) : (scheme === 'https' ? 443 : scheme.startsWith('socks5') ? 1080 : 80)
    if (parsed.username) {
      proxyAuth.value = parsed.password ? `${parsed.username}:${parsed.password}@` : `${parsed.username}@`
    }
  } catch {
    proxyMode.value = 'http'
    proxyScheme.value = 'http'
    proxyHost.value = value
    proxyPort.value = null
  }
}

// 根据表单状态拼装标准代理 URL；跟随系统时返回空字符串。
const composedProxy = computed(() => {
  if (proxyMode.value === 'system') return ''
  const host = proxyHost.value.trim()
  if (!host) return ''
  const formattedHost = host.includes(':') && !host.startsWith('[') ? `[${host}]` : host
  const portPart = proxyPort.value ? `:${proxyPort.value}` : ''
  return `${proxyScheme.value}://${proxyAuth.value}${formattedHost}${portPart}`
})

const proxyBadge = computed(() => {
  if (proxyMode.value === 'system') return {label: '跟随系统', tone: 'muted'}
  if (!proxyHost.value.trim() || !Number.isInteger(Number(proxyPort.value)) || Number(proxyPort.value) < 1 || Number(proxyPort.value) > 65535) {
    return {label: '配置不完整', tone: 'error'}
  }
  return {label: proxyScheme.value.toUpperCase(), tone: 'active'}
})
const dialog = ref<'password' | 'command' | null>(null)
const newPassword = ref('')
const username = ref('')
const command = ref('')
const commandError = ref('')
const currentCommand = ref(false)
const savedSettings = ref('')
const canSave = computed(() => changed.value && !invalidSettings.value && !working.value)

// 保存与脏状态比较共用同一份参数，忽略输入结尾的空行和空格。
const draft = computed(() => {
  const current = settings.value
  if (!current) return undefined
  return {
    ...current,
    dataDir: current.dataDir.trim(),
    address: current.address.trim(),
    port: Number(current.port),
    minHeap: Number(current.minHeap),
    maxHeap: Number(current.maxHeap),
    jvmArgs: extraArgs.value.split('\n').map(line => line.trim()).filter(Boolean),
    downloadProxy: composedProxy.value,
  }
})
const changed = computed(() => draft.value !== undefined && JSON.stringify(draft.value) !== savedSettings.value)
watchEffect(() => {
  settingsDirty.value = changed.value
})

// 数字输入允许临时清空，只有完整且有效的参数才能保存。
const invalidSettings = computed(() => {
  const current = draft.value
  if (!current) return ''
  if (!current.dataDir || !current.address) return '请填写配置目录和绑定地址。'
  if (!Number.isInteger(current.port) || current.port < 1 || current.port > 65535) return '服务端口须在 1 到 65535 之间。'
  if (!Number.isInteger(current.minHeap) || !Number.isInteger(current.maxHeap) || current.minHeap < 1 || current.maxHeap < current.minHeap) {
    return '最大堆内存须大于或等于初始值，初始值至少为 1 MiB。'
  }
  if (proxyMode.value !== 'system') {
    const host = proxyHost.value.trim()
    const port = Number(proxyPort.value)
    if (!host) return '请填写下载代理的主机地址。'
    if (!Number.isInteger(port) || port < 1 || port > 65535) return '下载代理端口须在 1 到 65535 之间。'
    try {
      const parsed = new URL(current.downloadProxy)
      if (!parsed.host || !['http:', 'https:', 'socks5:', 'socks5h:'].includes(parsed.protocol)) {
        return '下载代理地址格式无效。'
      }
    } catch {
      return '下载代理地址格式无效。'
    }
  }
  return ''
})
const saveHint = computed(() => {
  if (invalidSettings.value) return invalidSettings.value
  if (!changed.value) return '所有更改已保存'
  return running.value ? '有未保存的更改，重启服务后生效。' : '有未保存的更改'
})

// 启动设置只在初始化或保存后读取，避免覆盖用户正在填写的表单。
async function loadSettings() {
  const loaded = await Desktop.getSettings()
  settings.value = {...loaded, downloadProxy: loaded.downloadProxy ?? ''}
  extraArgs.value = settings.value.jvmArgs?.join('\n') ?? ''
  parseProxyToForm(settings.value.downloadProxy)
  savedSettings.value = JSON.stringify(draft.value)
}

// 放弃当前未保存的表单更改，恢复为最近一次已保存配置。
function discardChanges() {
  if (!savedSettings.value) return
  const parsed = JSON.parse(savedSettings.value) as Settings
  settings.value = {...parsed}
  extraArgs.value = parsed.jvmArgs?.join('\n') ?? ''
  parseProxyToForm(parsed.downloadProxy)
}

// 展示当前或下次启动的命令。命令始终使用后端的实际启动参数。
async function showLaunchCommand(current = false) {
  currentCommand.value = current
  command.value = ''
  commandError.value = ''
  dialog.value = 'command'
  try {
    const result = await Desktop.getLaunchCommand(current)
    if (currentCommand.value === current) command.value = result
  } catch (error) {
    if (currentCommand.value === current) commandError.value = error instanceof Error ? error.message : String(error)
  }
}

// 将表单提交给 Go，可让运行中的服务立即应用新设置。
function saveSettings(restart: boolean) {
  const current = draft.value
  if (!current || !canSave.value) return
  return act(async () => {
    await Desktop.saveSettings(current, restart)
    await loadSettings()
  }, '启动设置已保存')
}

// 选择数据目录后保留在表单，统一通过保存操作应用。
function pickDataDirectory() {
  return act(async () => {
    const path = await Desktop.pickPath('data')
    if (path && settings.value) settings.value.dataDir = path
  })
}

// 在文件管理器中打开当前填写的数据目录。
function openDataDirectory() {
  const dir = settings.value?.dataDir
  if (!dir) return
  return act(() => Desktop.openDataDirectory(dir))
}

// 系统登录项独立即时生效，并重新读取操作系统返回的状态。
function setAutoStart(enabled: boolean | null) {
  return act(async () => {
    await Desktop.setAutoStart(Boolean(enabled))
    autoStart.value = await Desktop.getAutoStart()
  })
}

// 打开弹窗前读取当前用户名，并清空密码输入。
function openPassword() {
  return act(async () => {
    username.value = await Desktop.getLoginUsername()
    newPassword.value = ''
    dialog.value = 'password'
  })
}

// 通过 Go 将用户名和新密码写入服务配置文件。
function submitPassword() {
  const user = username.value.trim()
  const pass = newPassword.value.trim()
  if (!user || !pass) {
    notify('请输入用户名和新密码')
    return
  }
  return act(async () => {
    await Desktop.changePassword(user, pass)
    dialog.value = null
    newPassword.value = ''
  }, '登录信息已更新')
}

// 每次进入页面刷新外部状态，同时保留尚未保存的启动参数。
async function refreshSettingsPage() {
  try {
    if (!settings.value) await loadSettings()
    const [saved, jdks, openAtLogin] = await Promise.all([
      Desktop.getSettings(), Desktop.getJDKs(), Desktop.getAutoStart(),
    ])
    selectedJava.value = jdks?.find(jdk => jdk.id === saved.jdkId)
    autoStart.value = openAtLogin
  } catch (error) {
    notify(error instanceof Error ? error.message : String(error))
  }
}

onActivated(refreshSettingsPage)
onDeactivated(() => {
  dialog.value = null
  // 离开设置页时清空尚未提交的密码。
  newPassword.value = ''
})
</script>

<template>
  <div class="settings-page">
    <header class="page-header settings-header">
      <div>
        <h1>启动设置</h1>
        <p class="page-subtitle">配置数据目录、监听端口、JVM 堆内存与桌面偏好</p>
      </div>
      <v-btn variant="tonal" color="primary" prepend-icon="mdi-console-line" @click="showLaunchCommand()">
        查看启动命令
      </v-btn>
    </header>

    <template v-if="settings">
      <div class="settings-grid">
        <section class="panel settings-card settings-wide">
          <h2>
            <v-icon icon="mdi-server-network-outline" size="20"/>
            服务配置
          </h2>
          <div class="settings-fields">
            <div class="field-with-button settings-wide">
              <v-text-field v-model="settings.dataDir" label="配置与数据目录" variant="outlined" density="comfortable"
                            hide-details :disabled="working"/>
              <v-btn variant="tonal" prepend-icon="mdi-folder-search-outline" :disabled="working"
                     @click="pickDataDirectory">浏览
              </v-btn>
              <v-btn variant="text" prepend-icon="mdi-folder-open-outline"
                     :disabled="working || !settings.dataDir.trim()" @click="openDataDirectory">打开目录
              </v-btn>
            </div>
            <v-text-field v-model="settings.address" label="绑定 IP 地址" variant="outlined" density="comfortable"
                          hint="127.0.0.1 仅限本机访问，0.0.0.0 监听所有 IPv4 网卡。" persistent-hint
                          :disabled="working"/>
            <v-number-input v-model="settings.port" label="服务端口" :min="1" :max="65535" :precision="0"
                            control-variant="stacked" variant="outlined" density="comfortable" hide-details
                            :disabled="working"/>
          </div>
        </section>

        <section class="panel settings-card settings-wide">
          <h2>
            <v-icon icon="mdi-language-java" size="20"/>
            Java 虚拟机
          </h2>
          <div class="runtime-row">
            <div>
              <div class="setting-title">下次启动的 JDK</div>
              <p class="setting-detail">
                {{ selectedJava ? 'Java ' + selectedJava.version + ' · ' + selectedJava.arch : '尚未选用 JDK' }}</p>
            </div>
            <v-btn variant="text" color="primary" append-icon="mdi-chevron-right" @click="emit('showJdks')">JDK 管理
            </v-btn>
          </div>
          <div class="settings-fields">
            <v-number-input v-model="settings.minHeap" label="初始堆内存" suffix="MiB" :min="1" :precision="0"
                            control-variant="stacked" variant="outlined" density="comfortable" hide-details
                            :disabled="working"/>
            <v-number-input v-model="settings.maxHeap" label="最大堆内存" suffix="MiB" :min="1" :precision="0"
                            control-variant="stacked" variant="outlined" density="comfortable" hide-details
                            :disabled="working"/>
          </div>
          <details class="extra-arguments">
            <summary>
              <span>额外 JVM 参数</span>
              <span v-if="draft?.jvmArgs.length" class="setting-detail">{{ draft.jvmArgs.length }} 项</span>
              <v-icon icon="mdi-chevron-down" size="19"/>
            </summary>
            <v-textarea v-model="extraArgs" aria-label="额外 JVM 参数" placeholder="每行填写一个 JVM 参数" rows="3"
                        variant="outlined" density="comfortable" hide-details :disabled="working"/>
          </details>
        </section>

        <section class="panel settings-card">
          <h2>
            <v-icon icon="mdi-connection" size="20"/>
            服务接口
          </h2>
          <div class="preference-row">
            <div>
              <div class="setting-title">Swagger</div>
              <p class="setting-detail">接口文档</p>
            </div>
            <v-btn v-if="running && status?.swagger" size="small" icon="mdi-open-in-new" variant="text"
                   aria-label="打开 Swagger 接口文档" @click="act(() => Desktop.openWeb('swagger'))"/>
            <v-switch v-model="settings.swagger" aria-label="启用 Swagger" color="primary" density="compact"
                      hide-details :disabled="working"/>
          </div>
          <div class="preference-row">
            <div>
              <div class="setting-title">MCP</div>
              <p class="setting-detail">工具接入</p>
            </div>
            <v-btn v-if="running && status?.mcp" size="small" icon="mdi-content-copy" variant="text"
                   aria-label="复制 MCP 接入地址"
                   @click="act(() => Desktop.copyText(status?.url + '/api/mcp'), 'MCP 接入地址已复制')"/>
            <v-switch v-model="settings.mcp" aria-label="启用 MCP" color="primary" density="compact" hide-details
                      :disabled="working"/>
          </div>
        </section>

        <section class="panel settings-card">
          <h2>
            <v-icon icon="mdi-account-cog-outline" size="20"/>
            桌面与账户
          </h2>
          <div class="preference-row">
            <div>
              <div class="setting-title">登录时启动</div>
              <p class="setting-detail">登录系统时启动桌面端和 ani-rss</p>
            </div>
            <v-switch :model-value="autoStart" aria-label="登录系统时启动 ani-rss" color="primary" density="compact"
                      hide-details :disabled="working" @update:model-value="setAutoStart"/>
          </div>
          <div class="preference-row">
            <span class="setting-title">Web UI 密码</span>
            <v-btn variant="tonal" size="small" :disabled="working" @click="openPassword">重设密码</v-btn>
          </div>
          <div class="preference-row">
            <div>
              <div class="setting-title">桌面端更新</div>
              <p class="setting-detail">
                {{ desktopVersion ? `当前版本 v${desktopVersion}` : '更新 ani-rss-desktop 应用' }}
              </p>
            </div>
            <v-btn variant="tonal" size="small" :disabled="working"
                   @click="act(Desktop.checkDesktopUpdate)">检查更新</v-btn>
          </div>
        </section>

        <section class="panel settings-card settings-wide proxy-section">
          <div class="proxy-head">
            <div>
              <h2>
                <v-icon icon="mdi-earth" size="20"/>
                网络与下载代理
              </h2>
              <p class="proxy-subtitle">仅用于桌面端拉取 ani-rss 发行版与 Temurin JDK，不影响 ani-rss 服务自身的代理配置。</p>
            </div>
            <span class="proxy-badge mono" :class="`is-${proxyBadge.tone}`">
              <span class="proxy-badge-dot"/>
              {{ proxyBadge.label }}
            </span>
          </div>

          <div class="proxy-mode-group" role="radiogroup" aria-label="下载代理模式">
            <button
                v-for="item in proxyModeOptions"
                :key="item.id"
                type="button"
                role="radio"
                class="proxy-mode-btn"
                :class="{ 'is-active': proxyMode === item.id }"
                :aria-checked="proxyMode === item.id"
                :disabled="working"
                @click="switchProxyMode(item.id)">
              <span class="proxy-mode-label">{{ item.label }}</span>
              <span class="proxy-mode-desc">{{ item.desc }}</span>
            </button>
          </div>

          <div v-if="proxyMode === 'system'" class="proxy-system-banner">
            <v-icon icon="mdi-information-outline" size="18"/>
            <span>当前未指定独立代理，桌面端将自动跟随系统环境变量（<code class="mono">HTTP_PROXY</code> / <code class="mono">HTTPS_PROXY</code> / <code class="mono">ALL_PROXY</code>）。</span>
          </div>

          <div v-else class="proxy-config-body">
            <div class="proxy-fields">
              <v-select
                  v-model="proxyScheme"
                  :items="proxySchemeItems"
                  label="协议"
                  variant="outlined"
                  density="comfortable"
                  hide-details
                  :disabled="working"/>
              <v-text-field
                  v-model="proxyHost"
                  label="代理主机"
                  placeholder="127.0.0.1"
                  variant="outlined"
                  density="comfortable"
                  hide-details
                  :disabled="working"/>
              <v-number-input
                  v-model="proxyPort"
                  label="端口"
                  :min="1"
                  :max="65535"
                  :precision="0"
                  control-variant="stacked"
                  variant="outlined"
                  density="comfortable"
                  hide-details
                  :disabled="working"/>
            </div>

            <div class="proxy-footer-bar">
              <div class="proxy-presets">
                <span class="proxy-presets-label">常用端口</span>
                <button
                    v-for="preset in proxyPresets"
                    :key="preset.label"
                    type="button"
                    class="proxy-preset-chip mono"
                    :class="{ 'is-selected': proxyHost.trim() === preset.host && proxyPort === preset.port }"
                    :disabled="working"
                    @click="applyProxyPreset(preset.host, preset.port)">
                  :{{ preset.label }}
                </button>
              </div>
              <div v-if="composedProxy" class="proxy-preview mono selectable-text" :title="composedProxy">
                {{ composedProxy }}
              </div>
            </div>
          </div>
        </section>
      </div>

      <footer class="panel settings-footer" :class="{ 'is-dirty': changed && !invalidSettings, 'is-invalid': !!invalidSettings }">
        <div class="save-status" role="status">
          <v-icon
              class="save-status-icon"
              size="18"
              :icon="invalidSettings ? 'mdi-alert-circle-outline' : changed ? 'mdi-circle-edit-outline' : 'mdi-check-circle-outline'"/>
          <span class="save-hint">{{ saveHint }}</span>
        </div>
        <div class="heading-actions">
          <v-btn v-if="changed" variant="text" prepend-icon="mdi-restore" :disabled="working"
                 @click="discardChanges">放弃更改
          </v-btn>
          <v-btn :color="running ? undefined : 'primary'" :variant="running ? 'tonal' : 'flat'"
                 prepend-icon="mdi-content-save-outline" :disabled="!canSave"
                 @click="saveSettings(false)">保存设置
          </v-btn>
          <v-btn v-if="running" color="primary" variant="flat" prepend-icon="mdi-restart"
                 :disabled="!canSave" @click="saveSettings(true)">保存并重启
          </v-btn>
        </div>
      </footer>
    </template>
  </div>

  <v-dialog :model-value="dialog !== null" :persistent="busy" :max-width="dialog === 'command' ? 720 : 520"
            @update:model-value="value => { if (!value) dialog = null }">
    <v-card v-if="dialog === 'password'" class="dialog-card">
      <v-card-title>修改 Web UI 登录信息</v-card-title>
      <v-form @submit.prevent="submitPassword">
        <v-card-text>
          <v-text-field v-model="username" label="用户名" autocomplete="username"
                        variant="outlined" density="compact"/>
          <v-text-field v-model="newPassword" label="新密码" autocomplete="new-password"
                        type="text" variant="outlined" density="compact" hide-details/>
          <p class="form-note">写入服务数据目录中的 config.v2.json。{{ active ? '保存时将重启当前服务。' : '' }}</p>
        </v-card-text>
        <v-card-actions>
          <v-spacer/>
          <v-btn :disabled="busy" @click="dialog = null">取消</v-btn>
          <v-btn type="submit" color="primary" variant="flat" :loading="busy"
                 :disabled="!username.trim() || !newPassword.trim()">确定
          </v-btn>
        </v-card-actions>
      </v-form>
    </v-card>
    <v-card v-else-if="dialog === 'command'" class="dialog-card">
      <v-card-title>启动命令</v-card-title>
      <v-card-text>
        <div class="heading-actions mb-3">
          <v-btn :variant="currentCommand ? 'text' : 'tonal'" color="primary" @click="showLaunchCommand(false)">
            下次启动
          </v-btn>
          <v-btn v-if="active" :variant="currentCommand ? 'tonal' : 'text'" color="primary"
                 @click="showLaunchCommand(true)">当前进程
          </v-btn>
        </div>
        <pre v-if="command" class="command-output mono selectable-text">{{ command }}</pre>
        <p v-else>{{ commandError || '正在读取启动命令…' }}</p>
        <p v-if="!currentCommand" class="form-note">使用已保存的启动设置。</p>
      </v-card-text>
      <v-card-actions>
        <v-spacer/>
        <v-btn @click="dialog = null">关闭</v-btn>
        <v-btn color="primary" variant="flat" prepend-icon="mdi-content-copy" :disabled="!command"
               @click="act(() => Desktop.copyText(command), '启动命令已复制')">复制命令
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<style scoped>
.settings-page {
  container-type: inline-size;
}

.settings-header {
  margin-bottom: 20px;
}

.settings-grid, .settings-fields {
  display: grid;
  gap: 16px;
}

.settings-grid {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.settings-wide {
  grid-column: 1 / -1;
}

.settings-fields {
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  align-items: start;
}

.settings-card h2 {
  display: flex;
  align-items: center;
  gap: 9px;
  margin-bottom: 17px;
}

.settings-card h2 .v-icon {
  color: var(--accent);
}

.settings-card .field-with-button {
  align-items: stretch;
}

.settings-card .field-with-button .v-input {
  min-width: 0;
}

.settings-card .field-with-button .v-btn {
  height: auto !important;
  min-height: 48px;
}

.runtime-row, .preference-row {
  display: flex;
  align-items: center;
  gap: 10px;
}

.runtime-row {
  justify-content: space-between;
  margin-bottom: 16px;
  padding: 9px 10px 9px 13px;
  border-radius: 9px;
  background: var(--settings-highlight);
}

.preference-row {
  min-height: 52px;
  padding-block: 6px;
}

.preference-row + .preference-row {
  border-top: 1px solid var(--line);
  margin-top: 4px;
}

.proxy-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}

.proxy-head h2 {
  margin-bottom: 4px;
}

.proxy-subtitle {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--muted);
}

.proxy-badge {
  display: inline-flex;
  align-items: center;
  flex: none;
  gap: 6px;
  height: 24px;
  padding: 0 10px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 640;
  color: var(--muted);
  background: var(--settings-highlight);
  border: 1px solid var(--line);
}

.proxy-badge-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}

.proxy-badge.is-active {
  color: var(--accent);
  background: var(--accent-soft);
  border-color: var(--accent-border);
}

.proxy-badge.is-error {
  color: rgb(var(--v-theme-error));
  background: rgba(245, 108, 108, 0.14);
  border-color: rgba(245, 108, 108, 0.3);
}

.proxy-mode-group {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
  padding: 4px;
  border-radius: 12px;
  background: var(--settings-highlight);
  border: 1px solid var(--line);
}

.proxy-mode-btn {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  padding: 9px 12px;
  border-radius: 9px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--ink);
  cursor: pointer;
  text-align: left;
  transition: background-color 0.16s ease, border-color 0.16s ease, color 0.16s ease;
}

.proxy-mode-btn:hover:not(:disabled):not(.is-active) {
  background: var(--nav-hover);
}

.proxy-mode-btn.is-active {
  background: var(--paper-solid);
  border-color: var(--accent-border);
  box-shadow: 0 1px 3px rgba(15, 23, 42, 0.08);
}

.proxy-mode-btn:disabled {
  opacity: 0.55;
  cursor: default;
}

.proxy-mode-label {
  font-size: 13px;
  font-weight: 640;
  color: var(--ink);
}

.proxy-mode-btn.is-active .proxy-mode-label {
  color: var(--accent);
}

.proxy-mode-desc {
  font-size: 11.5px;
  color: var(--muted);
}

.proxy-system-banner {
  display: flex;
  align-items: center;
  gap: 9px;
  margin-top: 14px;
  padding: 11px 14px;
  border-radius: 10px;
  border: 1px dashed var(--line-strong);
  background: var(--settings-highlight);
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.5;
}

.proxy-system-banner .v-icon {
  color: var(--accent);
  flex: none;
}

.proxy-system-banner code {
  padding: 1px 5px;
  border-radius: 5px;
  font-size: 11.5px;
  color: var(--ink);
  background: var(--paper-solid);
  border: 1px solid var(--line);
}

.proxy-config-body {
  display: grid;
  gap: 12px;
  margin-top: 14px;
}

.proxy-fields {
  display: grid;
  grid-template-columns: 140px minmax(0, 1fr) 150px;
  gap: 12px;
  align-items: start;
}

.proxy-footer-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px 14px;
  padding: 9px 12px;
  border-radius: 10px;
  background: var(--settings-highlight);
  border: 1px solid var(--line);
}

.proxy-presets {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.proxy-presets-label {
  font-size: 12px;
  color: var(--muted);
  margin-right: 2px;
}

.proxy-preset-chip {
  height: 24px;
  padding: 0 9px;
  border-radius: 999px;
  border: 1px solid var(--line);
  background: var(--paper-solid);
  color: var(--muted);
  font-size: 11.5px;
  font-weight: 560;
  cursor: pointer;
  transition: border-color 0.15s ease, color 0.15s ease, background-color 0.15s ease;
}

.proxy-preset-chip:hover:not(:disabled) {
  border-color: var(--line-strong);
  color: var(--ink);
}

.proxy-preset-chip.is-selected {
  color: var(--accent);
  background: var(--accent-soft);
  border-color: var(--accent-border);
}

.proxy-preview {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  font-weight: 560;
  color: var(--ink);
  opacity: 0.85;
}

@container (max-width: 580px) {
  .proxy-mode-group {
    grid-template-columns: 1fr;
  }

  .proxy-fields {
    grid-template-columns: 1fr;
  }
}

.preference-row > :first-child {
  flex: 1 1 auto;
  min-width: 0;
}

.preference-row .v-switch {
  flex: 0 0 auto;
}

.setting-title {
  font-size: 14px;
  font-weight: 630;
}

.setting-detail {
  color: var(--muted);
  font-size: 12px;
  margin-top: 2px;
}

.extra-arguments {
  margin-top: 16px;
  border-top: 1px solid var(--line);
}

.extra-arguments summary {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 14px 0 1px;
  cursor: pointer;
  font-size: 14px;
  font-weight: 630;
}

.extra-arguments summary::-webkit-details-marker {
  display: none;
}

.extra-arguments summary .v-icon {
  margin-left: auto;
  color: var(--muted);
}

.extra-arguments[open] summary {
  margin-bottom: 12px;
}

.extra-arguments[open] summary .v-icon {
  transform: rotate(180deg);
}

.settings-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px 16px;
  margin-top: 16px;
  padding: 14px 20px;
  transition: border-color 0.2s ease, background-color 0.2s ease;
}

.settings-footer.is-dirty {
  border-color: color-mix(in srgb, var(--accent) 34%, var(--line));
}

.settings-footer.is-invalid {
  border-color: rgba(245, 108, 108, 0.36);
}

.save-status {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.save-status-icon {
  color: var(--running);
  flex: none;
}

.settings-footer.is-dirty .save-status-icon {
  color: var(--accent);
}

.settings-footer.is-invalid .save-status-icon,
.settings-footer.is-invalid .save-hint {
  color: rgb(var(--v-theme-error));
}

.save-hint {
  color: var(--muted);
  font-size: 13px;
  font-weight: 500;
}

.settings-footer.is-dirty .save-hint {
  color: var(--ink);
}

@container (max-width: 620px) {
  .settings-grid {
    grid-template-columns: 1fr;
  }
}

@container (max-width: 460px) {
  .settings-fields {
    grid-template-columns: 1fr;
  }

  .settings-footer {
    flex-wrap: wrap;
  }
}
</style>
