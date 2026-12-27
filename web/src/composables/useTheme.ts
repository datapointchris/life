import { watch } from 'vue'
import { useAuthStore } from '@/stores/auth'
import { createLogger } from '@/utils/logger'
import themesFile from './themes.json'

const logger = createLogger('Theme')

// themes.json is the look's one definition, and the stylesheet generates its color variables from it.

// JSON widens each string to `string`, so a field holding one of a few words is checked as it is read.
function oneOf<T extends string>(field: string, value: string, allowed: readonly T[]): T {
  const match = allowed.find((word) => word === value)
  if (match === undefined) {
    throw new Error(`themes.json gives ${field} as ${JSON.stringify(value)}, where one of ${allowed.join(', ')} belongs`)
  }
  return match
}

// --- Theme System ---

export interface ThemeColors {
  primaryDarker: string
  primary: string
  primaryLighter: string
  text: string
  accent: string
  accentLight: string
  secondary: string
  tertiary: string
  info: string
  subtle: string
  error: string
  warning: string
  success: string
}

export interface ThemeDefinition {
  id: string
  name: string
  type: 'color' | 'named'
  // For 'color' themes: the OKLCH hue every role whose hueSource is `base` takes
  hue?: number
  // For 'named' themes: a fixed color for each role it lists
  colors?: ThemeColors
  // Preview swatch color for the selector
  swatch: string
}

// A person with no saved preference starts on these, as the API's defaults do.
export const defaultThemeId: string = themesFile.defaultTheme
export const defaultAccentHue: number = themesFile.defaultAccentHue
export const defaultFontId: string = themesFile.defaultFont

export type ColorRole = keyof typeof themesFile.roles

// The color a role takes at these hues, by the rule _colors.scss's role-color writes with CSS variables
export function roleColor(role: ColorRole, hues: { baseHue: number; accentHue: number }): string {
  const { lightness, chroma, hueSource, hueTurn } = themesFile.roles[role]
  const source = oneOf(`the hueSource of role ${role}`, hueSource, ['base', 'accent'] as const)
  const hue = source === 'base' ? hues.baseHue : hues.accentHue
  return `oklch(${lightness} ${chroma} ${(hue + hueTurn) % 360})`
}

const colorRoles = { ...themesFile.roles, ...themesFile.fixedColors }

// Typed by ThemeColors, so a named theme's role that themes.json does not define fails the type check.
function roleVariable(role: keyof ThemeColors): string {
  return colorRoles[role].cssVariable
}

// Every variable a named theme may override, cleared when switching away
const NAMED_THEME_VARS = Object.values(colorRoles).map((role) => role.cssVariable)

// CSS variables for custom accent/tertiary hues (cleared when switching to named themes)
const CUSTOM_HUE_VARS = ['--accent-hue'] as const

export const themes: ThemeDefinition[] = themesFile.themes.map((theme) => ({
  ...theme,
  type: oneOf(`the type of theme ${theme.id}`, theme.type, ['color', 'named'] as const),
}))

const defaultTheme = themes.find((theme) => theme.id === defaultThemeId)
if (defaultTheme?.hue === undefined) {
  throw new Error(`themes.json gives defaultTheme as ${defaultThemeId}, and no color theme with a hue has that id`)
}

// The base hue a color preview takes when the chosen theme has none
export const defaultThemeHue: number = defaultTheme.hue

function clearNamedThemeOverrides() {
  const el = document.documentElement
  for (const prop of NAMED_THEME_VARS) {
    el.style.removeProperty(prop)
  }
}

function clearCustomHueOverrides() {
  const el = document.documentElement
  for (const prop of CUSTOM_HUE_VARS) {
    el.style.removeProperty(prop)
  }
}

export function applyTheme(themeName: string) {
  // Random picks from ALL themes — color hues and named palettes
  if (themeName === 'random') {
    const nonRandomThemes = themes.filter((t) => t.id !== 'random')
    const pick = nonRandomThemes[Math.floor(Math.random() * nonRandomThemes.length)]
    if (!pick) return
    applyTheme(pick.id)
    logger.info('random_theme_picked', { picked: pick.id })
    return
  }

  const theme = themes.find((t) => t.id === themeName)
  if (!theme) {
    logger.warning('theme_unknown', { theme: themeName })
    return
  }

  if (theme.type === 'color' && theme.hue !== undefined) {
    clearNamedThemeOverrides()
    document.documentElement.style.setProperty('--base-hue', String(theme.hue))
    logger.info('theme_applied', { theme: theme.id, type: 'color', hue: theme.hue })
  } else if (theme.type === 'named' && theme.colors) {
    clearCustomHueOverrides()
    const el = document.documentElement
    for (const role of Object.keys(theme.colors) as (keyof ThemeColors)[]) {
      el.style.setProperty(roleVariable(role), theme.colors[role])
    }
    logger.info('theme_applied', { theme: theme.id, type: 'named' })
  }
}

/**
 * Apply a custom accent hue. Only works with color themes (not named themes).
 */
export function applyAccentHue(hue: number) {
  document.documentElement.style.setProperty('--accent-hue', String(hue))
  logger.info('accent_hue_applied', { hue })
}

export function getThemeById(themeId: string): ThemeDefinition | undefined {
  return themes.find((t) => t.id === themeId)
}

// Legacy helper for tests
export function getThemeHue(themeName: string): number | null {
  const theme = themes.find((t) => t.id === themeName)
  return theme?.hue ?? null
}

// --- Font System ---

// One weight's files in web/public/fonts/. A Google font has no web file, because the web loads it from Google.
export interface FontFile {
  weight: number
  webFile: string | null
  phoneFile: string
}

export interface FontDefinition {
  id: string
  name: string
  // The family name the @font-face rules and the font's own files declare
  family: string
  // The CSS font-family stack: the family, then its generic fallback
  cssFontFamily: string
  category: 'monospace' | 'sans-serif'
  source: 'google' | 'self-hosted'
  files: FontFile[]
}

export const fonts: FontDefinition[] = themesFile.fonts.map((font) => {
  const category = oneOf(`the category of font ${font.id}`, font.category, ['monospace', 'sans-serif'] as const)
  return {
    ...font,
    category,
    source: oneOf(`the source of font ${font.id}`, font.source, ['google', 'self-hosted'] as const),
    cssFontFamily: `"${font.family}", ${category}`,
  }
})

function googleFontsUrl(font: FontDefinition): string {
  const family = font.family.replace(/ /g, '+')
  const weights = font.files.map((file) => file.weight).join(';')
  return `https://fonts.googleapis.com/css2?family=${family}:wght@${weights}&display=swap`
}

const loadedGoogleFonts = new Set<string>()

function loadGoogleFont(font: FontDefinition) {
  if (loadedGoogleFonts.has(font.id)) return

  const link = document.createElement('link')
  link.rel = 'stylesheet'
  link.href = googleFontsUrl(font)
  document.head.appendChild(link)
  loadedGoogleFonts.add(font.id)
}

export function applyFont(fontId: string) {
  const font = fonts.find((f) => f.id === fontId)
  if (!font) {
    logger.warning('font_unknown', { fontId })
    return
  }

  if (font.source === 'google') {
    loadGoogleFont(font)
  }

  document.documentElement.style.setProperty('--ff-base', font.cssFontFamily)
  logger.info('font_applied', { fontId: font.id, family: font.cssFontFamily })
}

export function getFontById(fontId: string): FontDefinition | undefined {
  return fonts.find((f) => f.id === fontId)
}

// --- Combined Initialization ---

export function useTheme() {
  const auth = useAuthStore()

  watch(
    () => auth.preferences?.theme_color,
    (themeName) => {
      if (themeName) {
        applyTheme(themeName)
      }
    },
    { immediate: true }
  )

  watch(
    () => auth.preferences?.font_family,
    (fontId) => {
      if (fontId && typeof fontId === 'string') {
        applyFont(fontId)
      }
    },
    { immediate: true }
  )

  // Apply custom accent hue (only for color themes, not named)
  watch(
    () => auth.preferences?.custom_accent_hue,
    (hue) => {
      if (typeof hue === 'number') {
        const currentTheme = themes.find((t) => t.id === auth.preferences?.theme_color)
        if (currentTheme?.type === 'color') {
          applyAccentHue(hue)
        }
      }
    },
    { immediate: true }
  )
}
