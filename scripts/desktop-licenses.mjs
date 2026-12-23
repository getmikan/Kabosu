/**
 * Kabosu's licenses folder: Kabosu's own LICENSE and the notices of what it is built from,
 * which their licenses want to go with every copy (packaging/licenses/README.txt, which goes
 * in it, says what each file covers).
 *
 * prebuild writes build/licenses/ (writeLicenses); the notices of the interface come from
 * the frontend build (frontend/dist/THIRD-PARTY-NOTICES.txt, third-party-notices.ts). After
 * the Wails build, `node scripts/desktop-licenses.mjs <dir>` puts the whole folder at <dir>
 * for the macOS app, the Linux archive, packages and AppImage; the Windows installer takes
 * the same files itself (packaging/windows/project.nsi).
 */
import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const SELF = fileURLToPath(import.meta.url)
const ROOT = path.resolve(path.dirname(SELF), '..')
const DESKTOP = path.join(ROOT, 'apps/sloth-clash-desktop')
export const LICENSES_DIR = path.join(DESKTOP, 'build/licenses')
const WEB_NOTICES = path.join(DESKTOP, 'frontend/dist/THIRD-PARTY-NOTICES.txt')

/** The files of the folder; THIRD-PARTY-NOTICES-web.txt is the frontend build's. */
export const LICENSE_FILES = [
  'README.txt',
  'LICENSE',
  'THIRD-PARTY-NOTICES.txt',
  'THIRD-PARTY-NOTICES-web.txt',
  'THIRD-PARTY-NOTICES-core.txt',
  'THIRD-PARTY-NOTICES-service.txt',
  'GEODATA-NOTICES.txt',
]

/** The platforms Kabosu is released for. */
const PLATFORMS = [
  'windows/amd64',
  'windows/arm64',
  'darwin/amd64',
  'darwin/arm64',
  'linux/amd64',
  'linux/arm64',
]

/**
 * Writes the notices of a Go program to out with scripts/notices: the license and notice
 * files of every module its packages use on any of the platforms, and Go's license. dir is
 * the program's module; env the Go environment of its build.
 */
export function goNotices({
  dir,
  name,
  out,
  platforms,
  tags = '',
  cgo = '0',
  env = process.env,
}) {
  const goEnv = { ...env }
  // The tool itself runs on this machine; it sets GOOS and GOARCH for each platform.
  for (const key of ['GOOS', 'GOARCH', 'GOARM', 'GOAMD64']) delete goEnv[key]
  const args = ['run', '.', '-C', dir, '-name', name, '-o', out, '-cgo', cgo]
  args.push('-platforms', platforms.join(' '))
  if (tags) args.push('-tags', tags)
  const result = spawnSync('go', args, {
    cwd: path.join(ROOT, 'scripts/notices'),
    stdio: ['ignore', 'inherit', 'inherit'],
    env: goEnv,
  })
  if (result.error) throw result.error
  if (result.status !== 0)
    throw new Error(`the notices of ${name} failed (exit ${result.status})`)
}

/**
 * build/licenses/: everything but the interface's notices. core and service are the
 * notices files of the Citrus build and of the Kabosu service release.
 */
export function writeLicenses({ core, service }) {
  fs.rmSync(LICENSES_DIR, { recursive: true, force: true })
  fs.mkdirSync(LICENSES_DIR, { recursive: true })
  const copy = (from, name) =>
    fs.copyFileSync(from, path.join(LICENSES_DIR, name))
  copy(path.join(ROOT, 'LICENSE'), 'LICENSE')
  copy(path.join(ROOT, 'packaging/licenses/README.txt'), 'README.txt')
  copy(
    path.join(ROOT, 'packaging/licenses/GEODATA-NOTICES.txt'),
    'GEODATA-NOTICES.txt',
  )
  copy(core, 'THIRD-PARTY-NOTICES-core.txt')
  copy(service, 'THIRD-PARTY-NOTICES-service.txt')
  // The tags of every release build (Wails adds desktop and production, Linux webkit2_41);
  // cgo as Wails builds it: on for macOS and Linux.
  goNotices({
    dir: DESKTOP,
    name: 'Kabosu',
    out: path.join(LICENSES_DIR, 'THIRD-PARTY-NOTICES.txt'),
    platforms: PLATFORMS,
    tags: 'desktop,production,webkit2_41',
    cgo: 'darwin,linux',
  })
}

/**
 * Puts the licenses folder at dir, refusing to if a file of it is missing. licenses and
 * web are where build/licenses/ and the interface's notices are.
 */
export function copyLicenses(
  dir,
  { licenses = LICENSES_DIR, web = WEB_NOTICES } = {},
) {
  const from = (name) =>
    name === 'THIRD-PARTY-NOTICES-web.txt' ? web : path.join(licenses, name)
  const missing = LICENSE_FILES.filter((name) => !fs.existsSync(from(name)))
  if (missing.length > 0)
    throw new Error(
      `licenses: ${missing.map(from).join(', ')} missing; run pnpm run prebuild and the Wails build first`,
    )
  fs.rmSync(dir, { recursive: true, force: true })
  fs.mkdirSync(dir, { recursive: true })
  for (const name of LICENSE_FILES)
    fs.copyFileSync(from(name), path.join(dir, name))
}

if (process.argv[1] && path.resolve(process.argv[1]) === SELF) {
  try {
    if (process.argv.length !== 3)
      throw new Error('Usage: node scripts/desktop-licenses.mjs <dir>')
    copyLicenses(path.resolve(process.argv[2]))
  } catch (error) {
    console.error(error.message)
    process.exit(1)
  }
}
