import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import { describe, expect, it } from 'vitest'

// The import dialog keeps inside short windows because it is an m3e-dialog:
// the library caps the dialog at min(560px, 100% - 48px) and scrolls only its
// content, while the title and the action row stay put (upstream 2ae84b02
// had to add this to a hand-rolled modal). These checks keep it that way.
const src = join(__dirname, '..')

describe('import dialog in short windows', () => {
  it('is built on the M3 Dialog', () => {
    const tsx = readFileSync(
      join(src, 'components/ImportProfileModal.tsx'),
      'utf8',
    )
    expect(tsx).toMatch(/<Dialog\b/)
    expect(tsx).not.toMatch(/modalOverlay|modalCard/)
  })

  it('no stylesheet lifts the dialog height cap or stops its content scrolling', () => {
    const dir = join(src, 'styles')
    const offenders: string[] = []
    for (const file of readdirSync(dir).filter((f) => f.endsWith('.css'))) {
      const css = readFileSync(join(dir, file), 'utf8')
      if (/--m3e-dialog-max-height\s*:/.test(css))
        offenders.push(`${file}: max-height token`)
      if (
        /\.m3DialogBody\s*\{[^}]*(?:overflow\s*:\s*hidden|height\s*:)/.test(css)
      )
        offenders.push(`${file}: .m3DialogBody fixes height or clips`)
    }
    expect(offenders).toEqual([])
  })
})
