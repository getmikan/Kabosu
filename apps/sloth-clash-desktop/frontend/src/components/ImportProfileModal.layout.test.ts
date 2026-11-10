import { describe, expect, it } from 'vitest'

import importModalSource from './ImportProfileModal.tsx?raw'

// The import dialog keeps inside short windows because it is an m3e-dialog:
// the library caps the dialog at min(560px, 100% - 48px) and scrolls only its
// content, while the title and the action row stay put (upstream 2ae84b02
// had to add this to a hand-rolled modal). These checks keep it that way.
const stylesheets = import.meta.glob<string>('../styles/*.css', {
  query: '?raw',
  import: 'default',
  eager: true,
})

describe('import dialog in short windows', () => {
  it('is built on the M3 Dialog', () => {
    expect(importModalSource).toMatch(/<Dialog\b/)
    expect(importModalSource).not.toMatch(/modalOverlay|modalCard/)
  })

  it('no stylesheet lifts the dialog height cap or stops its content scrolling', () => {
    expect(Object.keys(stylesheets).length).toBeGreaterThan(0)
    const offenders: string[] = []
    for (const [file, css] of Object.entries(stylesheets)) {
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
