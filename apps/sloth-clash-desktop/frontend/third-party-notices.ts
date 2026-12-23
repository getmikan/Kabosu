import {
  existsSync,
  readdirSync,
  readFileSync,
  realpathSync,
  statSync,
} from 'node:fs'
import { fileURLToPath } from 'node:url'

import type { Plugin, Rollup } from 'vite'

/** The names of license and notice files: LICENSE, LICENSE.md, LICENCE-MIT, COPYING, NOTICE,
 *  ThirdPartyNotices.txt and the like, not license.js or licenses.json. */
const NOTICE_FILE =
  /^(?:(?:un)?licen[cs]e|copying|copyright|notice|third[-_]?party[-_]?notices)(?:[-_. ].*)?$/i
const NOT_NOTICE = /\.(?:[cm]?[jt]sx?|json|map|css|html?|d\.ts)$/i

/** NOTICE and ThirdPartyNotices files credit authors and go with the license, but they are
 *  not one. */
const NOTICE_ONLY = /^(?:notice|third[-_]?party[-_]?notices)(?:[-_. ].*)?$/i

/** Whether files hold a license, not only notices. */
function hasLicense(files: { name: string }[]): boolean {
  return files.some((f) => !NOTICE_ONLY.test(f.name))
}

/** The directory of the npm package a module or asset came from, or undefined for our own. */
function packageDir(id: string): string | undefined {
  const file = id.split('?')[0].replaceAll('\\', '/')
  const at = file.lastIndexOf('/node_modules/')
  if (file.startsWith('\0') || at < 0) return undefined
  const root = file.slice(0, at + '/node_modules/'.length)
  const parts = file.slice(root.length).split('/')
  return root + parts.slice(0, parts[0].startsWith('@') ? 2 : 1).join('/')
}

/** Adds the package directories of every module and asset of a bundle to dirs. */
function collect(bundle: Rollup.OutputBundle, dirs: Set<string>) {
  for (const out of Object.values(bundle)) {
    const ids = out.type === 'chunk' ? out.moduleIds : out.originalFileNames
    for (const id of ids) {
      const dir = packageDir(id)
      if (dir) dirs.add(realpathSync(dir))
    }
  }
}

/** Line ends LF, no blank space at the ends of lines or blank lines at the ends of the text. */
function normalize(text: string): string {
  return text
    .replace(/\r\n?/g, '\n')
    .split('\n')
    .map((l) => l.trimEnd())
    .join('\n')
    .replace(/^\n+|\n+$/g, '')
}

/**
 * The license and notice files of the package in dir. Without a license among them,
 * licenses/<name>.txt comes first; without that either, nothing.
 */
function noticeFiles(dir: string, name: string) {
  const files = readdirSync(dir)
    .filter(
      (f) =>
        NOTICE_FILE.test(f) &&
        !NOT_NOTICE.test(f) &&
        statSync(`${dir}/${f}`).isFile(),
    )
    .sort()
    .map((f) => ({
      name: f,
      text: normalize(readFileSync(`${dir}/${f}`, 'utf8')),
    }))
  if (hasLicense(files)) return files
  // A package published without its license file: licenses/<name>.txt is the LICENSE of the
  // repository it comes from. Its notices still go with it.
  const own = fileURLToPath(
    new URL(`./licenses/${name.replace('/', '+')}.txt`, import.meta.url),
  )
  return existsSync(own)
    ? [
        { name: 'LICENSE', text: normalize(readFileSync(own, 'utf8')) },
        ...files,
      ]
    : []
}

/**
 * dist/THIRD-PARTY-NOTICES.txt: the license and notice files of every npm package the
 * interface takes code, styles, icons or fonts from, its editor's worker included. Their
 * licenses (MIT, ISC, BSD, Apache-2.0, OFL for the font) want them to go with every copy:
 * the installers and packages put the file in Kabosu's licenses folder as
 * THIRD-PARTY-NOTICES-web.txt (scripts/desktop-licenses.mjs). Packages that come with the
 * same files share one copy. A package without a license file (a NOTICE alone is not one)
 * fails the build: put the LICENSE of its repository in licenses/<name>.txt. Vite's
 * build.license leaves NOTICE files out (Apache-2.0 asks for them) and misses fonts a
 * stylesheet pulls in and what a worker bundles.
 *
 * plugin goes into plugins, worker() into worker.plugins: a worker is a bundle of its own,
 * and its packages are added to those of the page's.
 */
export function thirdPartyNotices(): { plugin: Plugin; worker: () => Plugin } {
  const workerDirs = new Set<string>()
  return {
    worker: () => ({
      name: 'kabosu-third-party-notices-worker',
      apply: 'build',
      generateBundle(_, bundle) {
        collect(bundle, workerDirs)
      },
    }),
    plugin: {
      name: 'kabosu-third-party-notices',
      apply: 'build',
      generateBundle(_, bundle) {
        const dirs = new Set(workerDirs)
        collect(bundle, dirs)
        const groups = new Map<
          string,
          { names: string[]; files: { name: string; text: string }[] }
        >()
        const missing: string[] = []
        for (const dir of [...dirs].sort()) {
          const pkg = JSON.parse(
            readFileSync(`${dir}/package.json`, 'utf8'),
          ) as { name: string; version: string }
          const files = noticeFiles(dir, pkg.name)
          const name = `${pkg.name} ${pkg.version}`
          if (files.length === 0) {
            missing.push(name)
            continue
          }
          const key = JSON.stringify(files)
          const group = groups.get(key) ?? { names: [], files }
          group.names.push(name)
          groups.set(key, group)
        }
        if (missing.length > 0)
          this.error(
            `no license file in the npm packages ${missing.join(', ')}`,
          )
        const rule = '='.repeat(80)
        const names = [...groups.values()].flatMap((g) => g.names).sort()
        let text = `Third-party notices: Kabosu, interface\n${rule}\n\nThe interface of Kabosu is built with the npm packages listed below. The\nlicense and notice files that come with each package follow the list;\npackages that come with the same files share one copy of them.\n\n${names.join('\n')}\n`
        for (const g of groups.values()) {
          text += `\n\n${rule}\n${g.names.join('\n')}\n${rule}\n`
          for (const f of g.files)
            text += `${g.files.length > 1 || f.name !== 'LICENSE' ? `\n--- ${f.name} ---\n` : ''}\n${f.text}\n`
        }
        this.emitFile({
          type: 'asset',
          fileName: 'THIRD-PARTY-NOTICES.txt',
          source: text,
        })
      },
    },
  }
}
