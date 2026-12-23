/**
 * Which kabosu-service a target's release holds. The service's Release CI builds every
 * target and uploads its binaries to the release of the same name, rebuilt in place
 * (getmikan/kabosu-service .github/workflows/release.yml), and prebuild bundles that
 * release's files (scripts/prebuild.mjs). Only the newest Release CI run uploads: a new
 * run cancels the older ones, and a job of a run that is no longer the newest skips its
 * upload. So a target's files come from the newest run whose job for that target ran its
 * "Release" step, built at that run's commit.
 *
 *   node scripts/service-release.mjs [--minimum X.Y.Z | --app-ref <commit>] <target>...
 *
 * Exits 0 when the release of every target holds at least the minimum version: by default
 * the app's expectedSlothServiceVersion in apps/sloth-clash-desktop/service_info.go, or in
 * that file at <commit> of this repository with --app-ref. An app bundled with an older
 * service asks for a reinstall that installs the same older service again. Exits 1 when a
 * target is not there yet: the newest run is still building it, or its release holds an
 * older version. Exits 2 on a usage or GitHub API error.
 *
 * The Mac jobs of desktop-artifacts.yml wait on it (mac-service), because the service's
 * Mac jobs can wait hours for a runner; macos-retry.yml re-runs them once it passes.
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const SELF = fileURLToPath(import.meta.url)
const ROOT = path.resolve(path.dirname(SELF), '..')
const SERVICE_INFO = 'apps/sloth-clash-desktop/service_info.go'
const SERVICE_REPO = 'getmikan/kabosu-service'
const API = 'https://api.github.com'

/** Compares dotted numeric versions as the app does (service_info.go
 * compareServiceVersions): a pre-release or build suffix is ignored. */
export function compareVersions(a, b) {
  const core = (v) => {
    const parts = String(v).split(/[-+]/)[0].split('.')
    return [0, 1, 2].map((i) => Number.parseInt(parts[i], 10) || 0)
  }
  const pa = core(a)
  const pb = core(b)
  for (let i = 0; i < 3; i++) {
    if (pa[i] !== pb[i]) return pa[i] < pb[i] ? -1 : 1
  }
  return 0
}

/** The expectedSlothServiceVersion of service_info.go's source. */
export function expectedServiceVersion(source) {
  const m = /^const expectedSlothServiceVersion = "([^"]+)"$/m.exec(source)
  if (!m) throw new Error(`no expectedSlothServiceVersion in ${SERVICE_INFO}`)
  return m[1]
}

/** The [package] version of a Cargo.toml. */
export function cargoVersion(toml) {
  const pkg = /^\[package\]$([\s\S]*?)(?=^\[|(?![\s\S]))/m.exec(toml)
  const m = pkg && /^version\s*=\s*"([^"]+)"/m.exec(pkg[1])
  if (!m) throw new Error('no [package] version in Cargo.toml')
  return m[1]
}

/** A run's job for target: release-update, whose matrix names the target, as in
 * "release-update (macos-latest, aarch64-apple-darwin, arm64)". */
export function jobFor(jobs, target) {
  return jobs.find((j) => {
    const m = /^release-update \((.*)\)$/.exec(j.name)
    return m?.[1].split(', ').includes(target)
  })
}

/** Whether a finished job put its files on the release: its "Release" step ran
 * (it is skipped when the run is no longer the newest, or on the other OS). */
export function uploaded(job) {
  return (job.steps ?? []).some(
    (s) => s.name === 'Release' && s.conclusion === 'success',
  )
}

/**
 * Where the files of target's release come from. runs: the Release CI runs, newest
 * first; jobsOf(run): the latest attempt of each of its jobs. Returns { state:
 * 'uploaded', run } for the run whose files they are, { state: 'building', run } when
 * the newest run has not finished that target yet (its files are about to change), or
 * { state: 'none' } when no run listed uploaded it.
 */
export async function provenance(runs, jobsOf, target) {
  for (const [i, run] of runs.entries()) {
    const job = jobFor(await jobsOf(run), target)
    if (!job) continue // the run stopped before its builds, e.g. in notices
    if (job.status !== 'completed') {
      // An older run still going is cancelled by the newest, or skips its upload.
      if (i === 0) return { state: 'building', run }
      continue
    }
    if (uploaded(job)) return { state: 'uploaded', run }
  }
  return { state: 'none' }
}

/**
 * Checks every target against minimum. versionAt(run) is the service version at the
 * run's commit. Returns one result per target: { target, ok, line }.
 */
export async function checkTargets({
  targets,
  minimum,
  runs,
  jobsOf,
  versionAt,
}) {
  const results = []
  for (const target of targets) {
    const p = await provenance(runs, jobsOf, target)
    const run =
      p.run && `Release CI run ${p.run.id} (${p.run.head_sha.slice(0, 7)})`
    if (p.state === 'building') {
      results.push({
        target,
        ok: false,
        line: `${target}: ${run}, the newest, has not finished it yet`,
      })
      continue
    }
    if (p.state === 'none') {
      results.push({
        target,
        ok: false,
        line: `${target}: none of the last ${runs.length} Release CI runs uploaded it`,
      })
      continue
    }
    const version = await versionAt(p.run)
    const ok = compareVersions(version, minimum) >= 0
    results.push({
      target,
      ok,
      line: `${target}: ${version} from ${run}${ok ? '' : `, older than ${minimum}`}`,
    })
  }
  return results
}

async function github(url) {
  const token = process.env.GH_TOKEN || process.env.GITHUB_TOKEN
  const res = await fetch(`${API}/${url}`, {
    headers: {
      Accept: 'application/vnd.github+json',
      'User-Agent': 'kabosu-ci',
      'X-GitHub-Api-Version': '2022-11-28',
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
    },
  })
  if (!res.ok) throw new Error(`GET ${url}: HTTP ${res.status}`)
  return res.json()
}

async function fileAt(repo, file, ref) {
  const r = await github(
    `repos/${repo}/contents/${file}?ref=${encodeURIComponent(ref)}`,
  )
  return Buffer.from(r.content, 'base64').toString('utf8')
}

async function main(argv) {
  let minimum
  let appRef
  const targets = []
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === '--minimum') minimum = argv[++i]
    else if (argv[i] === '--app-ref') appRef = argv[++i]
    else targets.push(argv[i])
  }
  if (targets.length === 0 || (argv.includes('--minimum') && !minimum)) {
    console.error(
      'usage: node scripts/service-release.mjs [--minimum X.Y.Z | --app-ref <commit>] <target>...',
    )
    return 2
  }
  if (!minimum) {
    const source = appRef
      ? await fileAt(
          process.env.GITHUB_REPOSITORY || 'getmikan/Kabosu',
          SERVICE_INFO,
          appRef,
        )
      : fs.readFileSync(path.join(ROOT, SERVICE_INFO), 'utf8')
    minimum = expectedServiceVersion(source)
  }
  const { workflow_runs: runs } = await github(
    `repos/${SERVICE_REPO}/actions/workflows/release.yml/runs?per_page=30`,
  )
  const jobs = new Map()
  const jobsOf = async (run) => {
    if (!jobs.has(run.id)) {
      const r = await github(
        `repos/${SERVICE_REPO}/actions/runs/${run.id}/jobs?filter=latest&per_page=100`,
      )
      jobs.set(run.id, r.jobs)
    }
    return jobs.get(run.id)
  }
  const versionAt = async (run) =>
    cargoVersion(await fileAt(SERVICE_REPO, 'Cargo.toml', run.head_sha))
  const results = await checkTargets({
    targets,
    minimum,
    runs,
    jobsOf,
    versionAt,
  })
  console.log(`kabosu-service ${minimum} or later wanted`)
  for (const r of results) console.log(`${r.ok ? 'ok ' : 'not'} ${r.line}`)
  return results.every((r) => r.ok) ? 0 : 1
}

if (process.argv[1] && path.resolve(process.argv[1]) === SELF) {
  main(process.argv.slice(2)).then(
    (code) => process.exit(code),
    (err) => {
      console.error(err.message)
      process.exit(2)
    },
  )
}
