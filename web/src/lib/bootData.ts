/**
 * The data the Go server puts into the HTML (`<script type="application/json" id="gg-data">`, docs/BRANDING.md §5).
 * Imports nothing but types: the script that fills the plans of a snapshot is built from it as well.
 */
import type { GuestConfig, Plan } from '@/lib/api/types'

export interface BootData {
  config?: GuestConfig
  plans?: Plan[]
}

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

/** The `gg-data` block of a document. Whatever is missing or malformed is left out; it never throws. */
export function readBootData(doc: Document = document): BootData {
  const text = doc.getElementById('gg-data')?.textContent
  if (!text) return {}
  let raw: unknown
  try {
    raw = JSON.parse(text)
  } catch {
    return {}
  }
  if (!isObject(raw)) return {}
  const { config, plans } = raw
  return {
    ...(isObject(config) && typeof config.app_name === 'string'
      ? { config: config as unknown as GuestConfig }
      : {}),
    ...(Array.isArray(plans) && plans.every((p) => isObject(p) && isObject(p.prices) && Array.isArray(p.tags))
      ? { plans: plans as Plan[] }
      : {}),
  }
}
