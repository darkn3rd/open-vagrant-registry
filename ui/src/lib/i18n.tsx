import i18n, { type Resource } from 'i18next'
import type { ReactElement } from 'react'
import { initReactI18next, Trans } from 'react-i18next'

// Every src/locales/<lang>.yaml becomes a language. vite.config.ts turns the
// YAML into an object at build time.
const files = import.meta.glob<{ default: Record<string, unknown> }>('../locales/*.yaml', { eager: true })
const resources: Resource = {}
for (const [path, mod] of Object.entries(files)) {
  const lang = path.match(/([\w-]+)\.yaml$/)![1]
  resources[lang] = { translation: mod.default }
}

const supported = Object.keys(resources).sort()
const STORAGE_KEY = 'ovr.lang'

// The language picked in the footer, else the first browser language we have
// (exactly, like en-GB, or by its base, like fr for fr-CA), else US English.
function match(lang: string | null | undefined) {
  if (!lang) return undefined
  if (supported.includes(lang)) return lang
  const base = lang.split('-')[0]
  return supported.includes(base) ? base : undefined
}
const lng = [localStorage.getItem(STORAGE_KEY), ...(navigator.languages ?? []), navigator.language].map(match).find(Boolean) ?? 'en'

i18n.use(initReactI18next).init({
  resources,
  lng,
  fallbackLng: 'en',
  supportedLngs: supported,
  // React already escapes text.
  interpolation: { escapeValue: false },
  // The text is bundled, so load it now: `locale` below needs it.
  initAsync: false,
  react: { useSuspense: false },
  // Without this, `missingKey` logs only when debug is on.
  saveMissing: import.meta.env.DEV,
  missingKeyHandler: (_lngs, _ns, key) => console.warn(`[i18n] missing text: ${key}`),
})

document.documentElement.lang = i18n.language

export const locale = i18n.language
export { t } from 'i18next'

/** Every language in src/locales, as [code, its own name]. */
export const languages = supported.map((l) => [l, i18n.t('meta.name', { lng: l })] as const)

/** Saves the choice and reloads, so dates and numbers switch too. */
export function setLanguage(lang: string) {
  localStorage.setItem(STORAGE_KEY, lang)
  window.location.reload()
}

const defaults: Record<string, ReactElement> = {
  b: <b />,
  code: <code className="rounded bg-zinc-100 px-1" />,
}

/**
 * Text with markup in it: <b>, <code> and any tag given in `components`,
 * such as <link> or <time/>. `values` fills {{name}} placeholders.
 */
export function Text({ k, values, components }: { k: string; values?: Record<string, unknown>; components?: Record<string, ReactElement> }) {
  return <Trans i18nKey={k} values={values} components={{ ...defaults, ...components }} />
}
