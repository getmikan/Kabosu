import { describe, expect, it } from 'vitest'

import { serialJobs } from './serial'

// A job of a test: it waits until the test lets it go, and writes when it
// starts and ends.
function gate(log: string[], name: string) {
  let open = () => {}
  const opened = new Promise<void>((resolve) => {
    open = resolve
  })
  const job = async () => {
    log.push(`${name} starts`)
    await opened
    log.push(`${name} ends`)
  }
  return { job, open }
}

describe('serialJobs', () => {
  it('starts a job once the one before it ended', async () => {
    const log: string[] = []
    const line = serialJobs()
    const first = gate(log, 'first')
    const second = gate(log, 'second')
    const done = [line(first.job), line(second.job)]
    second.open()
    await Promise.resolve()
    expect(log).toEqual(['first starts'])
    first.open()
    await Promise.all(done)
    expect(log).toEqual([
      'first starts',
      'first ends',
      'second starts',
      'second ends',
    ])
  })

  it('gives a job’s failure to whoever gave the job and goes on', async () => {
    const log: string[] = []
    const line = serialJobs()
    const failed = line(async () => {
      throw new Error('refused')
    })
    const next = line(async () => {
      log.push('next')
    })
    await expect(failed).rejects.toThrow('refused')
    await next
    expect(log).toEqual(['next'])
  })
})
