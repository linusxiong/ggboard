/** Damped springs for motion that follows a pointer: they keep their speed when the target changes half-way. */
export interface Spring {
  value: number
  velocity: number
  target: number
}

export const spring = (value = 0): Spring => ({ value, velocity: 0, target: value })

/**
 * Advances by `dt` seconds. `stiffness` 1/s², `damping` 1/s (critical at `2 * sqrt(stiffness)`, less overshoots).
 * Returns whether it is still moving; at rest it sits exactly on the target.
 */
export function step(s: Spring, dt: number, stiffness: number, damping: number, epsilon = 0.001): boolean {
  // Small fixed steps: a dropped frame must not make the integration blow up.
  for (let left = dt; left > 0; left -= 1 / 120) {
    const h = Math.min(left, 1 / 120)
    s.velocity += (stiffness * (s.target - s.value) - damping * s.velocity) * h
    s.value += s.velocity * h
  }
  if (Math.abs(s.target - s.value) < epsilon && Math.abs(s.velocity) < epsilon * 20) {
    s.value = s.target
    s.velocity = 0
    return false
  }
  return true
}
