import {computed, inject, type InjectionKey, onMounted, onUnmounted, provide, ref} from 'vue'
import {formatTransfer} from './format'
import {Desktop, type Status} from './mygo'

const desktopStateKey: InjectionKey<ReturnType<typeof provideDesktopState>> = Symbol('desktopState')

// 与后端 errDownloadCanceled 一致，用户主动取消时显示中性提示而不是错误。
const canceledMessage = '已取消下载'
export const openUpdateSignalKey = 'ani-rss-desktop.open-update'

// 在应用层维护进程状态及操作提示，让各个页面共用同一份桌面状态。
export function provideDesktopState() {
    const status = ref<Status>()
    const busy = ref(false)
    const notification = ref({open: false, message: '', color: 'error'})
    // 启动设置页的未保存状态，侧边栏据此提示。
    const settingsDirty = ref(false)
    // 托盘面板请求直接打开更新弹窗时的递增信号。
    const updateTrigger = ref(0)
    const desktopVersion = ref('')
    const running = computed(() => status.value?.state === 'running')
    const active = computed(() => ['starting', 'stopping', 'running'].includes(status.value?.state ?? ''))
    const working = computed(() => busy.value || Boolean(status.value?.operation))
    // 后台检查发现的 ani-rss 新版只作徽标提示，点击后才进入现有更新流程。
    const updateAvailable = computed(() => Boolean(status.value?.updateAvailable))
    const latestVersion = computed(() => status.value?.latestVersion ?? '')
    const progress = computed(() => status.value?.total ? Math.min(100, status.value.received / status.value.total * 100) : undefined)
    const transfer = computed(() => status.value ? formatTransfer(status.value.received, status.value.total, status.value.speed) : '')
    let polling = false
    let timer: ReturnType<typeof setInterval> | undefined

    // 显示后台操作结果或需要处理的错误。
    function notify(message: string, color = 'error') {
        notification.value = {open: true, message, color}
    }

    // 每次只读取一份进程状态，避免较慢的请求覆盖新状态。
    async function poll() {
        if (polling) return
        polling = true
        try {
            status.value = await Desktop.getStatus()
        } catch (error) {
            if (!status.value) notify(error instanceof Error ? error.message : String(error))
        } finally {
            polling = false
        }
    }

    // 串行处理页面提交，结束后刷新状态。
    async function act(task: () => Promise<unknown>, message = '') {
        if (busy.value) return
        busy.value = true
        try {
            await task()
            if (message) notify(message, 'success')
        } catch (error) {
            const text = error instanceof Error ? error.message : String(error)
            notify(text, text.includes(canceledMessage) ? 'secondary' : 'error')
        } finally {
            busy.value = false
            await poll()
        }
    }

    // 取消进行中的下载。下载期间 act 处于占用状态，因此直接调用后端。
    async function cancelDownload() {
        try {
            await Desktop.cancelDownload()
        } catch (error) {
            notify(error instanceof Error ? error.message : String(error))
        }
        await poll()
    }

    function startPolling() {
        if (timer !== undefined) return
        timer = setInterval(poll, 800)
    }

    function stopPolling() {
        if (timer === undefined) return
        clearInterval(timer)
        timer = undefined
    }

    // 窗口退到托盘或不可见时暂停轮询，恢复可见时立即刷新状态。
    function onVisibilityChange() {
        if (document.hidden) {
            stopPolling()
        } else {
            void poll()
            startPolling()
        }
    }

    // 监听托盘面板发出的跨窗口事件，直达主窗口更新弹窗。
    function onStorage(event: StorageEvent) {
        if (event.key === openUpdateSignalKey && event.newValue) {
            updateTrigger.value++
        }
    }

    onMounted(() => {
        if (!document.hidden) {
            void poll()
            startPolling()
        }
        document.addEventListener('visibilitychange', onVisibilityChange)
        window.addEventListener('storage', onStorage)
        // 版本号在运行期间不变，只读取一次。
        Desktop.getDesktopVersion().then(version => desktopVersion.value = version).catch(() => undefined)
    })
    onUnmounted(() => {
        stopPolling()
        document.removeEventListener('visibilitychange', onVisibilityChange)
        window.removeEventListener('storage', onStorage)
    })

    const state = {
        status, busy, notification, settingsDirty, updateTrigger, desktopVersion, running, active, working, progress, transfer,
        updateAvailable, latestVersion,
        notify, act, cancelDownload,
    }
    provide(desktopStateKey, state)
    return state
}

// 只由应用内的页面调用，读取桌面状态和操作方法。
export function useDesktopState() {
    const state = inject(desktopStateKey)
    if (!state) throw new Error('桌面状态尚未初始化')
    return state
}
