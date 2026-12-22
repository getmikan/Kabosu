import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'

import { OnlineLookupsContext } from '../hooks/useOnlineLookups'

import { FlagMark } from './FlagMark'

const flag = (lookups: boolean | null) =>
  renderToStaticMarkup(
    <OnlineLookupsContext value={lookups}>
      <FlagMark iso2="de" width={20} height={14} />
    </OnlineLookupsContext>,
  )

describe('FlagMark', () => {
  it('loads the flag image only when online lookups are on', () => {
    expect(flag(true)).toContain('src="https://flagcdn.com/w20/de.png"')
  })

  it.each([false, null])('makes no request when lookups are %s', (v) => {
    const html = flag(v)
    expect(html).not.toContain('<img')
    expect(html).not.toContain('flagcdn.com')
    // The emoji flag stays, so the row still shows the country.
    expect(html).toContain('proxyFlagEmoji')
  })
})
