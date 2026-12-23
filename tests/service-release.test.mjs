import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

import {
  cargoVersion,
  checkTargets,
  compareVersions,
  expectedServiceVersion,
  jobFor,
  provenance,
} from '../scripts/service-release.mjs'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const ARM = 'aarch64-apple-darwin'
const INTEL = 'x86_64-apple-darwin'

const run = (id, sha) => ({ id, head_sha: sha.padEnd(40, '0') })
const steps = (release) => [
  { name: 'Build', conclusion: 'success' },
  { name: 'Newest release run', conclusion: 'success' },
  { name: 'Release', conclusion: 'skipped' }, // the Windows one
  { name: 'Release', conclusion: release },
]
const macJob = (target, status, conclusion, release = 'success') => ({
  name:
    target === ARM
      ? `release-update (macos-latest, ${target}, arm64)`
      : `release-update (macos-15-intel, ${target}, x86_64)`,
  status,
  conclusion,
  steps:
    status === 'completed' && conclusion === 'success' ? steps(release) : [],
})

test('the app source and Cargo.toml give their versions', () => {
  const source = fs.readFileSync(
    path.join(ROOT, 'apps/sloth-clash-desktop/service_info.go'),
    'utf8',
  )
  assert.match(expectedServiceVersion(source), /^\d+\.\d+\.\d+$/)
  assert.throws(() => expectedServiceVersion('package main\n'), /no expected/)

  const toml = [
    '[package]',
    'name = "sloth_clash_service_ipc"',
    'version = "2.8.0"',
    '',
    '[dependencies]',
    'bitflags = { version = "2.9.1" }',
    '',
  ].join('\n')
  assert.equal(cargoVersion(toml), '2.8.0')
  assert.equal(cargoVersion('[package]\nversion = "1.2.3"'), '1.2.3')
  assert.throws(
    () => cargoVersion('[dependencies]\nversion = "2.9.1"\n'),
    /no \[package\] version/,
  )
})

test('versions compare as the app compares them', () => {
  assert.equal(compareVersions('2.8.0', '2.8.0'), 0)
  assert.equal(compareVersions('2.7.0', '2.8.0'), -1)
  assert.equal(compareVersions('2.10.0', '2.9.0'), 1)
  assert.equal(compareVersions('3.0.0', '2.99.99'), 1)
  assert.equal(compareVersions('2.8.0-rc.1', '2.8.0'), 0)
  assert.equal(compareVersions('2.8', '2.8.0'), 0)
})

test("a target's job is found by its matrix, not by a prefix", () => {
  const jobs = [
    { name: 'notices' },
    { name: 'release-update (windows-latest, i686-pc-windows-msvc)' },
    { name: 'release-update (windows-latest, x86_64-pc-windows-msvc)' },
    macJob(INTEL, 'queued', null),
  ]
  assert.equal(jobFor(jobs, 'x86_64-pc-windows-msvc'), jobs[2])
  assert.equal(jobFor(jobs, INTEL), jobs[3])
  assert.equal(jobFor(jobs, ARM), undefined)
  assert.equal(jobFor(jobs, 'pc-windows-msvc'), undefined)
})

test('the files come from the newest run that uploaded them', async () => {
  const runs = [run(3, 'c3'), run(2, 'c2'), run(1, 'c1')]
  const jobs = {
    // The newest run: Intel is still waiting for a runner, Apple Silicon was cancelled
    // without one, so its files are still those of an older run.
    3: [macJob(INTEL, 'queued', null), macJob(ARM, 'completed', 'cancelled')],
    // Stopped before its builds.
    2: [{ name: 'notices', status: 'completed', conclusion: 'failure' }],
    1: [
      macJob(INTEL, 'completed', 'success'),
      macJob(ARM, 'completed', 'success'),
    ],
  }
  const jobsOf = async (r) => jobs[r.id]

  assert.deepEqual(await provenance(runs, jobsOf, INTEL), {
    state: 'building',
    run: runs[0],
  })
  assert.deepEqual(await provenance(runs, jobsOf, ARM), {
    state: 'uploaded',
    run: runs[2],
  })

  // A run that was not the newest when it got to its upload skipped it.
  jobs[1] = [macJob(ARM, 'completed', 'success', 'skipped')]
  assert.deepEqual(await provenance(runs, jobsOf, ARM), { state: 'none' })

  // An older run still going does not count: the newest cancels it.
  jobs[3] = [macJob(ARM, 'completed', 'success')]
  jobs[2] = [macJob(ARM, 'in_progress', null)]
  assert.deepEqual(await provenance(runs, jobsOf, ARM), {
    state: 'uploaded',
    run: runs[0],
  })
})

test('every target must hold the minimum version', async () => {
  const runs = [run(9, 'b8de4d3'), run(8, 'a1b2c3d')]
  const jobs = {
    9: [macJob(INTEL, 'queued', null), macJob(ARM, 'completed', 'success')],
    8: [macJob(INTEL, 'completed', 'success')],
  }
  const versions = { 9: '2.8.0', 8: '2.7.0' }
  const check = (minimum, targets = [ARM, INTEL]) =>
    checkTargets({
      targets,
      minimum,
      runs,
      jobsOf: async (r) => jobs[r.id],
      versionAt: async (r) => versions[r.id],
    })

  assert.deepEqual(await check('2.8.0'), [
    {
      target: ARM,
      ok: true,
      line: `${ARM}: 2.8.0 from Release CI run 9 (b8de4d3)`,
    },
    {
      target: INTEL,
      ok: false,
      line: `${INTEL}: Release CI run 9 (b8de4d3), the newest, has not finished it yet`,
    },
  ])

  // Once the newest run's Intel job is cancelled, Intel still has 2.7.0.
  jobs[9][0] = macJob(INTEL, 'completed', 'cancelled')
  assert.deepEqual((await check('2.8.0', [INTEL]))[0], {
    target: INTEL,
    ok: false,
    line: `${INTEL}: 2.7.0 from Release CI run 8 (a1b2c3d), older than 2.8.0`,
  })
  assert.equal((await check('2.7.0', [INTEL]))[0].ok, true)

  jobs[8] = []
  assert.deepEqual((await check('2.7.0', [INTEL]))[0], {
    target: INTEL,
    ok: false,
    line: `${INTEL}: none of the last 2 Release CI runs uploaded it`,
  })
})
