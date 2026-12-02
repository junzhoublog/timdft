import { computed, ref } from 'vue'
import type { Language, Locale } from '../types/settings'
import { SUPPORTED_LOCALES } from '../types/settings'

import zhCN from './locales/zh-CN.json'
import en from './locales/en.json'

const messages: Record<Locale, Record<string, string>> = {
  'zh-CN': zhCN,
  en,
}

const currentLocale = ref<Locale>('en')

export const locale = computed(() => currentLocale.value)

// TIMDFT ships Simplified Chinese + English only (trimmed from upstream
// uniTerm's 11 locales); every other system language falls back to English.
const localePrefixMap: Record<string, Locale> = Object.fromEntries(
  SUPPORTED_LOCALES.filter((loc) => loc !== 'zh-CN').map((loc) => [loc, loc])
)

function resolveLocale(lang: Language): Locale {
  if (lang !== 'system') {
    if (SUPPORTED_LOCALES.includes(lang as Locale)) return lang as Locale
    return 'en'
  }

  if (typeof navigator === 'undefined' || !navigator.language) return 'en'

  const nav = navigator.language.toLowerCase()

  if (nav.startsWith('zh')) {
    // Hong Kong/Macao/Taiwan Chinese users fall back to Simplified Chinese.
    return 'zh-CN'
  }

  for (const [prefix, loc] of Object.entries(localePrefixMap)) {
    if (nav.startsWith(prefix)) return loc
  }

  return 'en'
}

export function setLocale(lang: Language) {
  currentLocale.value = resolveLocale(lang)
}

function translate(loc: Locale, key: string, params?: Record<string, string | number>): string {
  const msg = messages[loc]?.[key] ?? messages['en']?.[key] ?? key
  if (!params) return msg
  return msg.replace(/\{(\w+)\}/g, (_, k) => String(params[k] ?? `{${k}}`))
}

export function useI18n() {
  function t(key: string, params?: Record<string, string | number>): string {
    return translate(currentLocale.value, key, params)
  }
  return { t, locale }
}

export function t(key: string, params?: Record<string, string | number>): string {
  return translate(currentLocale.value, key, params)
}
