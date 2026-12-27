import { existsSync, readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import type { Importer } from 'sass'

// `@use '<path>.json' as <name>` reads the file as a module whose top-level keys are its variables,
// so `themes.json`'s `roles` reads as `<name>.$roles`. Objects become maps and arrays become lists.
export const jsonImporter: Importer<'async'> = {
  canonicalize(url, context) {
    if (!url.endsWith('.json')) return null
    const base = context.containingUrl
    if (!base && !url.startsWith('file:')) return null
    const canonical = base ? new URL(url, base) : new URL(url)
    return existsSync(fileURLToPath(canonical)) ? canonical : null
  },
  load(canonicalUrl) {
    const data: unknown = JSON.parse(readFileSync(fileURLToPath(canonicalUrl), 'utf8'))
    if (typeof data !== 'object' || data === null || Array.isArray(data)) {
      throw new Error(`${canonicalUrl.pathname} holds no JSON object, so it has no keys to read as variables`)
    }
    const variables = Object.entries(data).map(([key, value]) => {
      if (!/^[A-Za-z_][A-Za-z0-9_-]*$/.test(key)) {
        throw new Error(`${canonicalUrl.pathname} has the key ${JSON.stringify(key)}, which no Sass variable can be named`)
      }
      return `$${key}: ${sassValue(value)};`
    })
    return { contents: variables.join('\n'), syntax: 'scss' }
  },
}

function sassValue(value: unknown): string {
  if (value === null) return 'null'
  if (typeof value === 'number' || typeof value === 'boolean') return String(value)
  if (typeof value === 'string') return sassString(value)
  if (Array.isArray(value)) return value.length ? `(${value.map(sassValue).join(', ')},)` : '()'
  if (typeof value === 'object') {
    const entries = Object.entries(value).map(([key, item]) => `${sassString(key)}: ${sassValue(item)}`)
    return entries.length ? `(${entries.join(', ')})` : '()'
  }
  throw new Error(`JSON holds no ${typeof value}`)
}

// A control character takes Sass's hex escape, and `#{` is escaped so Sass reads no interpolation.
function sassString(text: string): string {
  const escaped = [...text]
    .map((char) => {
      const code = char.charCodeAt(0)
      if (code < 0x20) return `\\${code.toString(16)} `
      return char === '\\' || char === '"' ? `\\${char}` : char
    })
    .join('')
    .replace(/#\{/g, '\\#{')
  return `"${escaped}"`
}
