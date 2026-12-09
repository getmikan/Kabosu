/**
 * A line of jobs: each starts once the one before it ended, well or not, in
 * the order they were given. Two quick picks in two sections then reach the
 * core one after the other, whole, and the main group ends on the section
 * picked last.
 */
export function serialJobs(): (job: () => Promise<void>) => Promise<void> {
  let last: Promise<void> = Promise.resolve()
  return (job) => {
    const run = last.then(job)
    // A failed job is its giver's to handle (run rejects for it); the line
    // itself only waits for it to end.
    last = run.catch(() => undefined)
    return run
  }
}
