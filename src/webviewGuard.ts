// 屏蔽桌面 WebView 中破坏原生体验的浏览器默认行为（右键菜单、刷新、缩放）。
export function installWebViewGuards() {
    // 禁用原生右键菜单，仅在输入区或已选中的可复制区域放行。
    document.addEventListener('contextmenu', (e) => {
        const target = e.target as HTMLElement | null
        if (target?.closest('input, textarea, [contenteditable="true"]')) {
            return
        }
        if (target?.closest('.selectable-text') && window.getSelection()?.toString()) {
            return
        }
        e.preventDefault()
    })

    // 捕获阶段拦截页面刷新与网页缩放快捷键。
    window.addEventListener('keydown', (e) => {
        const mod = e.metaKey || e.ctrlKey
        const key = e.key
        const lowerKey = key.toLowerCase()
        const code = e.code

        // 禁止 F5、Cmd/Ctrl + R、Cmd/Ctrl + Shift + R 刷新页面。
        if (
            key === 'F5' ||
            code === 'F5' ||
            (mod && !e.altKey && (lowerKey === 'r' || code === 'KeyR'))
        ) {
            e.preventDefault()
            return
        }

        // 禁止 Cmd/Ctrl + (+ / = / - / _ / 0) 及小键盘缩放快捷键。
        if (
            mod &&
            !e.altKey &&
            (
                key === '+' ||
                key === '=' ||
                key === '-' ||
                key === '_' ||
                key === '0' ||
                code === 'Equal' ||
                code === 'Minus' ||
                code === 'Digit0' ||
                code === 'NumpadAdd' ||
                code === 'NumpadSubtract' ||
                code === 'Numpad0'
            )
        ) {
            e.preventDefault()
        }
    }, {capture: true})

    // 禁止 Ctrl/Cmd + 滚轮与 Windows 触控板双指捏合缩放。
    window.addEventListener('wheel', (e) => {
        if (e.ctrlKey || e.metaKey) {
            e.preventDefault()
        }
    }, {passive: false})

    // 禁止 macOS WKWebView 触控板捏合手势缩放。
    const preventGesture = (e: Event) => {
        e.preventDefault()
    }
    window.addEventListener('gesturestart', preventGesture, {passive: false})
    window.addEventListener('gesturechange', preventGesture, {passive: false})
    window.addEventListener('gestureend', preventGesture, {passive: false})
}
