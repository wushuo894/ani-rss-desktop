<script setup lang="ts">
import {computed, onActivated, onDeactivated, ref, watch} from 'vue'
import {useDesktopState} from '../desktopState'
import {Desktop, type JDK, type JDKRelease} from '../mygo'

const {status, busy, working, notify, act} = useDesktopState()
const jdks = ref<JDK[]>([])
const configuredJDK = ref('')
const dialog = ref<'addJDK' | 'removeJDK' | null>(null)
const jdkPath = ref('')
const jdkRelease = ref<string | null>(null)
const availableJDKs = ref<JDKRelease[]>([])
const loadingJDKs = ref(false)
const jdkSourceError = ref('')
const selectedForRemoval = ref<JDK>()

// 将可用与不可用 JDK 分组，不可用分组默认折叠；若正在使用或已选用则自动展开。
const usableJDKs = computed(() => jdks.value.filter(jdk => jdk.usable))
const unusableJDKs = computed(() => jdks.value.filter(jdk => !jdk.usable))
const jdkGroups = computed(() => [
  {key: 'usable' as const, items: usableJDKs.value, collapsible: false},
  ...(unusableJDKs.value.length ? [{key: 'unusable' as const, items: unusableJDKs.value, collapsible: true}] : []),
])
const hasActiveUnusableJDK = computed(() =>
    unusableJDKs.value.some(jdk => jdk.id === configuredJDK.value || jdk.id === status.value?.runningJdk),
)
const showUnusable = ref(false)

watch([hasActiveUnusableJDK, () => unusableJDKs.value.length], ([active, count]) => {
  if (active) showUnusable.value = true
  else if (count === 0) showUnusable.value = false
}, {immediate: true})

// 已安装的托管 JDK 版本集合，用于在下载列表中标注并阻止重复下载。
const installedVersions = computed(() => new Set(
    jdks.value.filter(jdk => jdk.managed && jdk.usable).map(jdk => jdk.version),
))
const releaseItems = computed(() => availableJDKs.value.map(release => {
  const installed = installedVersions.value.has(release.runtime)
  return {
    id: release.id,
    title: installed ? `${release.version}（已安装）` : release.version,
    installed,
  }
}))
const selectedReleaseInstalled = computed(() =>
    releaseItems.value.some(item => item.id === jdkRelease.value && item.installed),
)

// 刷新本机 JDK 列表和下次启动选中的条目。
async function refreshJDKs() {
  const [items, current] = await Promise.all([Desktop.getJDKs(), Desktop.getSettings()])
  jdks.value = items ?? []
  configuredJDK.value = current.jdkId
}

// 从 Adoptium 加载可下载版本，优先选中列表内的 Java 25。
async function loadJDKVersions() {
  if (loadingJDKs.value) return
  loadingJDKs.value = true
  jdkSourceError.value = ''
  try {
    availableJDKs.value = (await Desktop.getJDKVersions()) ?? []
    if (!availableJDKs.value.some(release => release.id === jdkRelease.value)) {
      jdkRelease.value = (availableJDKs.value.find(release => release.major === 25) ?? availableJDKs.value[0])?.id ?? null
    }
    if (!availableJDKs.value.length) jdkSourceError.value = '此系统暂无可下载的版本。'
  } catch (error) {
    jdkSourceError.value = error instanceof Error ? error.message : String(error)
  } finally {
    loadingJDKs.value = false
  }
}

// 下载选中的 API 发行版，并刷新本机安装列表。
function installJDK() {
  const release = jdkRelease.value
  if (!release || selectedReleaseInstalled.value) return
  return act(async () => {
    await Desktop.downloadJDK(release)
    await refreshJDKs()
  }, 'JDK 已安装')
}

// 根据 JDK 来源显示相应的删除确认文案。
function confirmRemove(jdk: JDK) {
  selectedForRemoval.value = jdk
  dialog.value = 'removeJDK'
}

onActivated(() => {
  void refreshJDKs().catch(error => notify(error instanceof Error ? error.message : String(error)))
  if (!availableJDKs.value.length) void loadJDKVersions()
})
onDeactivated(() => {
  dialog.value = null
})
</script>

<template>
  <div class="page-content">
    <header class="page-header">
      <div>
        <h1>JDK 管理</h1>
        <p class="page-subtitle">管理本机或托管的 Java 25+ 运行环境</p>
      </div>
      <div class="heading-actions">
        <v-btn variant="tonal" prepend-icon="mdi-magnify" :disabled="working"
               @click="act(async () => { await Desktop.discoverJDKs(); await refreshJDKs() }, '本机扫描完成')">
          扫描本机
        </v-btn>
        <v-btn color="primary" variant="flat" prepend-icon="mdi-plus" :disabled="working"
               @click="jdkPath = ''; dialog = 'addJDK'">
          手动添加
        </v-btn>
      </div>
    </header>

    <section class="panel">
      <div class="panel-heading">
        <div class="jdk-head-group">
          <h2>已添加的 JDK</h2>
          <span class="jdk-count-pill mono">
            {{ unusableJDKs.length ? `${usableJDKs.length} 个可用` : `${jdks.length} 个` }}
          </span>
        </div>
      </div>

      <template v-for="group in jdkGroups" :key="group.key">
        <div v-if="!group.collapsible && !group.items.length" class="jdk-empty">
          <span class="jdk-empty-icon"><v-icon icon="mdi-language-java" size="24"/></span>
          <div class="jdk-empty-title">暂无可用的 JDK</div>
          <div class="jdk-empty-desc">点击右上角扫描本机或手动添加，也可以在下方一键下载 Eclipse Temurin JDK 25</div>
        </div>

        <div v-else :class="{ 'jdk-unusable-section': group.collapsible }">
          <button
              v-if="group.collapsible"
              type="button"
              class="jdk-unusable-toggle"
              :class="{ 'is-open': showUnusable }"
              :aria-expanded="showUnusable"
              @click="showUnusable = !showUnusable">
            <span>不可用的 JDK</span>
            <span class="jdk-count-pill mono">{{ group.items.length }} 个</span>
            <v-icon icon="mdi-chevron-down" size="18"/>
          </button>

          <v-expand-transition>
            <div v-show="!group.collapsible || showUnusable">
              <div class="jdk-list" :class="{ 'jdk-unusable-list': group.collapsible }">
                <div
                    v-for="jdk in group.items"
                    :key="jdk.id"
                    class="jdk-card"
                    :class="{
                      'is-running': status?.runningJdk === jdk.id,
                      'is-selected': configuredJDK === jdk.id,
                      'is-invalid': !jdk.usable
                    }">
                  <div class="jdk-badge" :class="{ 'is-invalid': !jdk.usable }">
                    {{ jdk.major || '?' }}
                  </div>

                  <div class="jdk-info">
                    <div class="jdk-title-row">
                      <strong class="jdk-version">Java {{ jdk.version }}</strong>
                      <span class="jdk-meta-pill mono">{{ jdk.arch }}</span>
                      <span class="jdk-meta-pill">{{ jdk.managed ? 'Temurin 托管' : jdk.discovered ? '系统发现' : '手动添加' }}</span>
                      <span v-if="status?.runningJdk === jdk.id" class="jdk-status-pill is-running">使用中</span>
                      <span v-if="configuredJDK === jdk.id" class="jdk-status-pill is-selected">下次启动</span>
                      <span v-if="!jdk.usable" class="jdk-status-pill is-error">
                        {{ jdk.major < 25 ? '版本不兼容' : '路径不可用' }}
                      </span>
                    </div>
                    <div class="jdk-path-line mono selectable-text" :title="jdk.java">{{ jdk.java }}</div>
                  </div>

                  <div class="jdk-card-actions">
                    <v-btn
                        size="small"
                        variant="tonal"
                        color="primary"
                        :disabled="working || !jdk.usable || configuredJDK === jdk.id"
                        @click="act(async () => { await Desktop.selectJDK(jdk.id); await refreshJDKs() }, '已用于下次启动')">
                      {{ configuredJDK === jdk.id ? '已选用' : '选用' }}
                    </v-btn>
                    <v-btn
                        size="small"
                        variant="text"
                        color="error"
                        :disabled="working || status?.runningJdk === jdk.id"
                        @click="confirmRemove(jdk)">
                      {{ jdk.managed ? '删除' : '移除' }}
                    </v-btn>
                  </div>
                </div>
              </div>
            </div>
          </v-expand-transition>
        </div>
      </template>
    </section>

    <section class="panel">
      <div class="panel-heading">
        <div>
          <h2>下载 Eclipse Temurin</h2>
          <p class="jdk-section-desc">从 Adoptium 官方源下载并自动托管运行环境</p>
        </div>
      </div>
      <div class="download-controls">
        <v-select
            v-model="jdkRelease"
            :items="releaseItems"
            item-title="title"
            item-value="id"
            label="选择 JDK 发行版本"
            :loading="loadingJDKs"
            :disabled="loadingJDKs || !releaseItems.length || working"
            density="comfortable"
            variant="outlined"
            hide-details/>
        <v-btn
            icon="mdi-refresh"
            variant="tonal"
            aria-label="刷新可下载的 JDK"
            :disabled="loadingJDKs || working"
            @click="loadJDKVersions"/>
        <v-btn
            color="primary"
            variant="flat"
            prepend-icon="mdi-download"
            :disabled="working || !jdkRelease || selectedReleaseInstalled"
            @click="installJDK">
          {{ selectedReleaseInstalled ? '已安装' : '下载 JDK' }}
        </v-btn>
      </div>
      <p v-if="jdkSourceError" role="alert" class="form-note">{{ jdkSourceError }}</p>
    </section>
  </div>

  <v-dialog :model-value="dialog !== null" :persistent="busy" max-width="480"
            @update:model-value="value => { if (!value) dialog = null }">
    <v-card v-if="dialog === 'addJDK'" class="dialog-card jdk-dialog">
      <div class="jdk-dialog-header">
        <span class="jdk-dialog-icon is-accent">
          <v-icon icon="mdi-language-java" size="20"/>
        </span>
        <div class="jdk-dialog-title">
          <h3>手动添加 JDK</h3>
          <p>选择本机 Java 25+ 安装目录或 java 可执行文件</p>
        </div>
        <v-btn icon="mdi-close" variant="text" size="small" density="comfortable" :disabled="busy"
               aria-label="关闭" @click="dialog = null"/>
      </div>
      <v-form
          @submit.prevent="act(async () => { await Desktop.addJDK(jdkPath); await refreshJDKs(); dialog = null }, 'JDK 已添加')">
        <div class="jdk-dialog-body">
          <v-text-field
              v-model="jdkPath"
              label="JDK 路径"
              placeholder="输入或选择 JDK 目录 / java 可执行文件"
              prepend-inner-icon="mdi-folder-outline"
              variant="outlined"
              density="comfortable"
              clearable
              hide-details/>
          <div class="jdk-pick-row">
            <v-btn
                variant="tonal"
                prepend-icon="mdi-folder-search-outline"
                :disabled="busy"
                @click="act(async () => { const path = await Desktop.pickPath('jdk'); if (path) jdkPath = path })">
              选择目录
            </v-btn>
            <v-btn
                variant="tonal"
                prepend-icon="mdi-file-cog-outline"
                :disabled="busy"
                @click="act(async () => { const path = await Desktop.pickPath('java'); if (path) jdkPath = path })">
              选择可执行文件
            </v-btn>
          </div>
        </div>
        <div class="jdk-dialog-footer">
          <v-btn variant="text" :disabled="busy" @click="dialog = null">取消</v-btn>
          <v-btn type="submit" color="primary" variant="flat" prepend-icon="mdi-plus"
                 :disabled="!jdkPath?.trim()" :loading="busy">
            添加
          </v-btn>
        </div>
      </v-form>
    </v-card>

    <v-card v-else-if="dialog === 'removeJDK' && selectedForRemoval" class="dialog-card jdk-dialog">
      <div class="jdk-dialog-header">
        <span class="jdk-dialog-icon is-error">
          <v-icon icon="mdi-delete-outline" size="20"/>
        </span>
        <div class="jdk-dialog-title">
          <h3>{{ selectedForRemoval.managed ? '删除 JDK' : '移除 JDK' }}</h3>
          <p>Java {{ selectedForRemoval.version }} · {{ selectedForRemoval.arch }}</p>
        </div>
        <v-btn icon="mdi-close" variant="text" size="small" density="comfortable" :disabled="busy"
               aria-label="关闭" @click="dialog = null"/>
      </div>
      <div class="jdk-dialog-body">
        <p class="jdk-remove-copy">
          Java {{ selectedForRemoval.version }} 将从列表中移除。{{ selectedForRemoval.managed ? '对应的托管安装文件也将一并删除。' : '' }}
        </p>
      </div>
      <div class="jdk-dialog-footer">
        <v-btn variant="text" :disabled="busy" @click="dialog = null">取消</v-btn>
        <v-btn color="error" variant="flat" :loading="busy"
               @click="act(async () => { if (selectedForRemoval) await Desktop.deleteJDK(selectedForRemoval.id); await refreshJDKs(); dialog = null })">
          确定
        </v-btn>
      </div>
    </v-card>
  </v-dialog>
</template>

<style scoped>
.jdk-head-group {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.jdk-count-pill {
  display: inline-flex;
  align-items: center;
  height: 20px;
  padding: 0 8px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  color: var(--muted);
  background: var(--settings-highlight);
  border: 1px solid var(--line);
}

.jdk-dialog {
  overflow: hidden;
}

.jdk-dialog-header {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 18px 18px 14px 20px;
}

.jdk-dialog-icon {
  display: grid;
  flex: none;
  width: 38px;
  height: 38px;
  place-items: center;
  border-radius: 11px;
}

.jdk-dialog-icon.is-accent {
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
  color: var(--accent);
}

.jdk-dialog-icon.is-error {
  background: rgba(245, 108, 108, 0.14);
  border: 1px solid rgba(245, 108, 108, 0.28);
  color: #f56c6c;
}

.jdk-dialog-title {
  flex: 1;
  min-width: 0;
}

.jdk-dialog-title h3 {
  margin: 0;
  font-size: 16px;
  font-weight: 680;
  line-height: 1.25;
  color: var(--ink);
}

.jdk-dialog-title p {
  margin: 3px 0 0;
  font-size: 12px;
  line-height: 1.4;
  color: var(--muted);
}

.jdk-dialog-body {
  display: grid;
  gap: 12px;
  padding: 4px 20px 20px;
}

.jdk-pick-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.jdk-pick-row .v-btn {
  height: 38px !important;
  border-radius: 10px;
}

.jdk-remove-copy {
  margin: 0;
  font-size: 13.5px;
  line-height: 1.6;
  color: var(--muted);
}

.jdk-dialog-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px 16px;
  border-top: 1px solid var(--line);
}

.jdk-section-desc {
  margin-top: 2px;
  font-size: 12px;
  color: var(--muted);
}

.jdk-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.jdk-card {
  display: flex;
  align-items: center;
  gap: 13px;
  padding: 12px 14px;
  border-radius: 12px;
  border: 1px solid var(--line);
  background: var(--settings-highlight);
  transition: border-color 0.16s ease, background-color 0.16s ease;
}

.jdk-card:hover {
  border-color: var(--line-strong);
}

.jdk-card.is-selected {
  border-color: var(--accent-border);
  background: color-mix(in srgb, var(--accent) 6%, var(--settings-highlight));
}

.jdk-card.is-running {
  border-color: color-mix(in srgb, var(--running) 34%, transparent);
}

.jdk-card.is-invalid {
  opacity: 0.72;
}

.jdk-badge {
  width: 40px;
  height: 40px;
  flex-shrink: 0;
  border-radius: 11px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-family: "SF Mono", "JetBrains Mono", ui-monospace, monospace;
  font-size: 15px;
  font-weight: 760;
  color: var(--accent);
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
}

.jdk-badge.is-invalid {
  color: #f87171;
  background: rgba(248, 113, 113, 0.12);
  border-color: rgba(248, 113, 113, 0.28);
}

.jdk-info {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.jdk-title-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.jdk-version {
  font-size: 13.5px;
  font-weight: 680;
  color: var(--ink);
}

.jdk-meta-pill {
  display: inline-flex;
  align-items: center;
  height: 19px;
  padding: 0 7px;
  border-radius: 6px;
  font-size: 10.5px;
  font-weight: 550;
  color: var(--muted);
  background: var(--paper-solid);
  border: 1px solid var(--line);
}

.jdk-status-pill {
  display: inline-flex;
  align-items: center;
  height: 19px;
  padding: 0 7px;
  border-radius: 999px;
  font-size: 10.5px;
  font-weight: 650;
}

.jdk-status-pill.is-running {
  color: var(--running);
  background: var(--running-soft);
}

.jdk-status-pill.is-selected {
  color: var(--accent);
  background: var(--accent-soft);
}

.jdk-status-pill.is-error {
  color: #f87171;
  background: rgba(248, 113, 113, 0.14);
}

.jdk-path-line {
  font-size: 11px;
  color: var(--muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.jdk-card-actions {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.jdk-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  padding: 26px 16px 22px;
  text-align: center;
}

.jdk-empty-icon {
  width: 44px;
  height: 44px;
  border-radius: 12px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--accent);
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
  margin-bottom: 2px;
}

.jdk-empty-title {
  font-size: 13.5px;
  font-weight: 650;
  color: var(--ink);
}

.jdk-empty-desc {
  font-size: 12px;
  color: var(--muted);
}

.jdk-unusable-section {
  margin-top: 14px;
  padding-top: 10px;
  border-top: 1px solid var(--line);
}

.jdk-unusable-toggle {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--muted);
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  transition: color 0.16s ease, background-color 0.16s ease;
}

.jdk-unusable-toggle:hover {
  color: var(--ink);
  background: var(--nav-hover);
}

.jdk-unusable-toggle:focus-visible {
  outline: 2px solid var(--accent-border);
  outline-offset: 2px;
}

.jdk-unusable-toggle .v-icon {
  margin-left: auto;
  color: var(--muted);
  transition: transform 0.18s ease;
}

.jdk-unusable-toggle.is-open .v-icon {
  transform: rotate(180deg);
}

.jdk-unusable-list {
  padding-top: 10px;
}

@media (max-width: 680px) {
  .jdk-card {
    flex-wrap: wrap;
  }

  .jdk-card-actions {
    width: 100%;
    justify-content: flex-end;
    padding-top: 8px;
    border-top: 1px solid var(--line);
  }
}
</style>
