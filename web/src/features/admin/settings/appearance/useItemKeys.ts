import { useState } from 'react'
import { moveItem } from './model'

let serial = 0
const fresh = (n: number) => Array.from({ length: n }, () => ++serial)

/**
 * React keys for a list of plain values that is edited in place (rows without an id): they follow the rows through
 * moves and removals, so a row keeps its inputs' state and focus. Call `move` / `remove` together with the change
 * of the list itself; a length change from elsewhere (discard, added row) is picked up on the next render.
 */
export function useItemKeys(length: number) {
  const [keys, setKeys] = useState(() => fresh(length))
  let current = keys
  if (keys.length !== length) {
    current = keys.length < length ? [...keys, ...fresh(length - keys.length)] : keys.slice(0, length)
    setKeys(current)
  }
  return {
    keys: current,
    move: (from: number, to: number) => setKeys((k) => moveItem(k, from, to)),
    remove: (index: number) => setKeys((k) => k.filter((_, i) => i !== index)),
  }
}
