import assert from 'node:assert/strict'
import fs from 'node:fs/promises'
import os from 'node:os'
import path from 'node:path'
import test from 'node:test'

import { copyLicenses, LICENSE_FILES } from '../scripts/desktop-licenses.mjs'

test('the licenses folder gets every file, the interface notices renamed', async () => {
  const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'kabosu-licenses-'))
  try {
    const licenses = path.join(dir, 'build-licenses')
    const web = path.join(dir, 'dist', 'THIRD-PARTY-NOTICES.txt')
    await fs.mkdir(licenses)
    await fs.mkdir(path.dirname(web))
    for (const name of LICENSE_FILES)
      if (name !== 'THIRD-PARTY-NOTICES-web.txt')
        await fs.writeFile(path.join(licenses, name), name)
    await fs.writeFile(web, 'web')
    const out = path.join(dir, 'out', 'licenses')
    await fs.mkdir(out, { recursive: true })
    await fs.writeFile(path.join(out, 'stale.txt'), 'old')
    copyLicenses(out, { licenses, web })
    assert.deepEqual((await fs.readdir(out)).sort(), [...LICENSE_FILES].sort())
    assert.equal(
      await fs.readFile(path.join(out, 'THIRD-PARTY-NOTICES-web.txt'), 'utf8'),
      'web',
    )
    assert.equal(
      await fs.readFile(path.join(out, 'LICENSE'), 'utf8'),
      'LICENSE',
    )

    // A missing file stops packaging rather than shipping without it.
    await fs.rm(path.join(licenses, 'THIRD-PARTY-NOTICES-service.txt'))
    assert.throws(
      () => copyLicenses(out, { licenses, web }),
      /THIRD-PARTY-NOTICES-service\.txt missing/,
    )
    await fs.rm(web)
    assert.throws(
      () => copyLicenses(out, { licenses, web }),
      /dist.THIRD-PARTY-NOTICES\.txt/,
    )
  } finally {
    await fs.rm(dir, { recursive: true, force: true })
  }
})
