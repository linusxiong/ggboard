#!/usr/bin/env node
/** Checks the stylesheets under src/ against this project's own rules (lint/css.mjs). Part of `pnpm lint`. */
import fs from 'node:fs'
import path from 'node:path'
import { checkCss, customProperties } from '../lint/css.mjs'

const read = (dir) =>
  Object.fromEntries(
    fs
      .readdirSync(dir, { recursive: true })
      .filter((file) => file.endsWith('.css') && !file.endsWith('.min.css'))
      .map((file) => [path.join(dir, file), fs.readFileSync(path.join(dir, file), 'utf8')]),
  )

process.chdir(path.join(import.meta.dirname, '..'))
const files = read('src')
const heroui = new Set(Object.values(read('node_modules/@heroui/styles/dist')).flatMap(customProperties))
const findings = checkCss(files, heroui)
for (const line of findings) console.error(line)
console.log(`[lint-css] ${Object.keys(files).length} stylesheets, ${findings.length} findings`)
if (findings.length) process.exit(1)
