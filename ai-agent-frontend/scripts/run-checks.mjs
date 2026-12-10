import { spawnSync } from 'node:child_process'
import { readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const directory = new URL('./', import.meta.url)
const checks = readdirSync(directory, { withFileTypes: true })
  .filter(entry => entry.isFile() && /^verify-.+\.mjs$/.test(entry.name))
  .map(entry => entry.name)
  .sort()

if (!checks.length) throw new Error('未找到 verify-*.mjs 检查脚本')

for (const check of checks) {
  console.log(`\n=== ${check} ===`)
  const result = spawnSync(process.execPath, [fileURLToPath(new URL(check, directory))], { stdio: 'inherit' })
  if (result.error) throw result.error
  if (result.status !== 0) process.exitCode = 1
}
