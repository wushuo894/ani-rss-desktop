import 'vuetify/styles'
import './style.css'

import {createApp} from 'vue'
import {createVuetify} from 'vuetify'
import {VAlert} from 'vuetify/components/VAlert'
import {VApp} from 'vuetify/components/VApp'
import {VBtn} from 'vuetify/components/VBtn'
import {VCard, VCardActions, VCardText, VCardTitle} from 'vuetify/components/VCard'
import {VDialog} from 'vuetify/components/VDialog'
import {VForm} from 'vuetify/components/VForm'
import {VSpacer} from 'vuetify/components/VGrid'
import {VIcon} from 'vuetify/components/VIcon'
import {VNumberInput} from 'vuetify/components/VNumberInput'
import {VProgressLinear} from 'vuetify/components/VProgressLinear'
import {VSelect} from 'vuetify/components/VSelect'
import {VSwitch} from 'vuetify/components/VSwitch'
import {VTextField} from 'vuetify/components/VTextField'
import {VTextarea} from 'vuetify/components/VTextarea'
import {Ripple} from 'vuetify/directives/ripple'
import App from './App.vue'
import {mdiAliases, mdiSvgSet} from './icons'
import {installWebViewGuards} from './webviewGuard'

installWebViewGuards()

// 与 ani-rss-ui 保持完全一致的 Element Plus 蓝主色与深浅画布体系。
const vuetify = createVuetify({
    components: {
        VAlert,
        VApp,
        VBtn,
        VCard,
        VCardActions,
        VCardText,
        VCardTitle,
        VDialog,
        VForm,
        VIcon,
        VNumberInput,
        VProgressLinear,
        VSelect,
        VSpacer,
        VSwitch,
        VTextField,
        VTextarea,
    },
    directives: {
        Ripple,
    },
    icons: {
        defaultSet: 'mdi',
        aliases: mdiAliases,
        sets: {
            mdi: mdiSvgSet,
        },
    },
    theme: {
        defaultTheme: 'desktop',
        themes: {
            desktopDark: {
                dark: true,
                colors: {
                    background: '#0b0e14',
                    surface: '#151922',
                    'surface-bright': '#1a1f2b',
                    'surface-variant': '#1e2433',
                    primary: '#409eff',
                    'on-primary': '#ffffff',
                    secondary: '#909399',
                    success: '#34d399',
                    error: '#f56c6c',
                    warning: '#e6a23c',
                },
            },
            desktop: {
                dark: false,
                colors: {
                    background: '#f4f6fa',
                    surface: '#ffffff',
                    'surface-bright': '#ffffff',
                    'surface-variant': '#eef1f6',
                    primary: '#409eff',
                    'on-primary': '#ffffff',
                    secondary: '#606266',
                    success: '#10b981',
                    error: '#f56c6c',
                    warning: '#e6a23c',
                },
            },
        },
    },
})

createApp(App).use(vuetify).mount('#app')
