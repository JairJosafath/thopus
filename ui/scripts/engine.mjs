// Builds the ontology engine's program that server.mjs asks (cmd/thopus-explorer,
// #818) into bin/, as ui/Dockerfile does for the image:
//
//   node scripts/engine.mjs              fails without Go
//   node scripts/engine.mjs --optional   only says so: the page then draws the plain graph

import { spawnSync } from 'node:child_process'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { EXPLORER } from '../explorer.mjs'

const root = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', '..')
const { status, error } = spawnSync(
  'go',
  ['build', '-trimpath', '-ldflags=-s -w', '-o', EXPLORER, './cmd/thopus-explorer'],
  { cwd: root, stdio: 'inherit', env: { ...process.env, CGO_ENABLED: '0' } },
)
if (status !== 0) {
  console.error(`The ontology engine isn't built${error ? `: ${error.message}` : ''}. It needs Go (go.mod).`)
  if (!process.argv.includes('--optional')) process.exit(1)
}
