import { describe, expect, it } from 'vitest'

import {
  appEntry,
  appName,
  baseDomain,
  entryKey,
  parseRouteEntry,
  routableServers,
  routeEntries,
  routeTitle,
  serviceEntries,
  serviceName,
  siteEntry,
  splitRouteInput,
  suggestServices,
} from './routes'

describe('routableServers', () => {
  it('lists groups before their servers, once each, without built-ins or own proxies', () => {
    expect(
      routableServers([
        { name: '🍊 Mikan', proxies: ['NL', 'US', 'DIRECT'] },
        { name: 'Auto', proxies: ['NL', '👤 Work'] },
        { name: 'GLOBAL', proxies: ['🍊 Mikan', 'REJECT'] },
      ]),
    ).toEqual(['🍊 Mikan', 'Auto', 'NL', 'US'])
  })
})

describe('appName', () => {
  it('takes the file name from Windows and POSIX paths', () => {
    expect(appName('C:\\Apps\\Telegram.exe')).toBe('Telegram.exe')
    expect(appName('/Applications/Telegram.app/Contents/MacOS/Telegram')).toBe(
      'Telegram',
    )
    expect(appName('chrome.exe')).toBe('chrome.exe')
  })
})

describe('parseRouteEntry', () => {
  const geosite = new Set(['discord', 'category-ai-!cn'])
  const read = (text: string) => {
    const entry = parseRouteEntry(text, geosite)
    return entry && [entry.kind, entry.value]
  }

  it('tells sites from apps from addresses', () => {
    expect(read('youtube.com')).toEqual(['suffix', 'youtube.com'])
    expect(read(' YouTube.COM ')).toEqual(['suffix', 'youtube.com'])
    expect(read('www.youtube.com')).toEqual(['suffix', 'youtube.com'])
    expect(read('почта.рф')).toEqual(['suffix', 'почта.рф'])
    expect(read('.ru')).toEqual(['suffix', 'ru'])
    expect(read('+.example.com')).toEqual(['suffix', 'example.com'])
    expect(read('=api.example.com')).toEqual(['exact', '=api.example.com'])
    expect(read('*.example.com')).toEqual(['wildcard', '*.example.com'])
    expect(read('Telegram.exe')).toEqual(['app', 'Telegram.exe'])
    expect(read('C:\\Program Files (x86)\\Steam\\steam.exe')).toEqual([
      'app',
      'C:\\Program Files (x86)\\Steam\\steam.exe',
    ])
    expect(read('/usr/bin/curl')).toEqual(['app', '/usr/bin/curl'])
    expect(read('1.2.3.4')).toEqual(['ip', '1.2.3.4/32'])
    expect(read('1.2.3.0/24')).toEqual(['ip', '1.2.3.0/24'])
    expect(read('2001:db8::1')).toEqual(['ip', '2001:db8::1/128'])
    expect(read('2001:db8::/32')).toEqual(['ip', '2001:db8::/32'])
  })

  it('keeps the host of a pasted address', () => {
    expect(read('https://www.example.com:8443/a?b#c')).toEqual([
      'suffix',
      'example.com',
    ])
    expect(read('http://user:pw@example.com/')).toEqual([
      'suffix',
      'example.com',
    ])
    expect(read('example.com:443')).toEqual(['suffix', 'example.com'])
    expect(read('http://1.2.3.4:8080/x')).toEqual(['ip', '1.2.3.4/32'])
    expect(read('[2001:db8::1]:443')).toEqual(['ip', '2001:db8::1/128'])
  })

  it('makes a bare word a service when the database has it, else a word to look for', () => {
    expect(read('discord')).toEqual(['geosite', 'geosite:discord'])
    expect(read('Discord')).toEqual(['geosite', 'geosite:discord'])
    expect(read('video')).toEqual(['keyword', 'keyword:video'])
    expect(read('почта')).toBeNull()
  })

  it('reads explicit prefixes and mihomo rules', () => {
    expect(read('geosite:Discord')).toEqual(['geosite', 'geosite:discord'])
    expect(read('geoip:RU')).toEqual(['geoip', 'geoip:ru'])
    expect(read('keyword:Video')).toEqual(['keyword', 'keyword:video'])
    expect(read('DOMAIN-SUFFIX,x.org,Proxy')).toEqual(['suffix', 'x.org'])
    expect(read('domain,x.org')).toEqual(['exact', '=x.org'])
    expect(read('DOMAIN-KEYWORD,video,DIRECT')).toEqual([
      'keyword',
      'keyword:video',
    ])
    expect(read('GEOSITE,category-ai-!cn')).toEqual([
      'geosite',
      'geosite:category-ai-!cn',
    ])
    expect(read('GEOIP,telegram,Proxy,no-resolve')).toEqual([
      'geoip',
      'geoip:telegram',
    ])
    expect(read('IP-CIDR,10.0.0.0/8,DIRECT')).toEqual(['ip', '10.0.0.0/8'])
    expect(read('PROCESS-NAME,chrome.exe,DIRECT')).toEqual([
      'app',
      'chrome.exe',
    ])
  })

  it('rejects what the backend would', () => {
    for (const bad of [
      '',
      '  ',
      'a b',
      'exa(mple.com',
      '*',
      '*.*',
      '=',
      'geosite:',
      'geosite:a b',
      'geosite:!cn',
      'keyword:',
      'keyword:почта',
      '1.2.3.4/33',
      '1.2.3.4/abc',
      '2001:db8::/129',
      'RULE-SET,x,DIRECT',
      'DOMAIN-REGEX,^a$',
      'MATCH,DIRECT',
      'a..b',
    ]) {
      expect(parseRouteEntry(bad, geosite), bad).toBeNull()
    }
  })
})

describe('stored forms', () => {
  it('reads back what parsing produced', () => {
    for (const text of [
      'youtube.com',
      '=api.example.com',
      '*.example.com',
      'keyword:video',
      'geosite:discord',
      'geoip:ru',
      '1.2.3.4',
      '1.2.3.0/24',
      '2001:db8::1',
    ]) {
      const entry = parseRouteEntry(text)!
      expect(siteEntry(entry.value)).toEqual(entry)
    }
  })

  it('shows values without their prefix or full-length mask', () => {
    expect(siteEntry('geosite:discord').text).toBe('discord')
    expect(siteEntry('=a.org').text).toBe('a.org')
    expect(siteEntry('1.2.3.4/32').text).toBe('1.2.3.4')
    expect(siteEntry('2001:db8::1/128').text).toBe('2001:db8::1')
    expect(siteEntry('1.2.3.0/24').text).toBe('1.2.3.0/24')
    expect(appEntry('C:\\Apps\\a.exe').text).toBe('a.exe')
  })

  it('compares apps ignoring case, sites by their stored form', () => {
    expect(entryKey(appEntry('Chrome.exe'))).toBe(
      entryKey(appEntry('chrome.EXE')),
    )
    expect(entryKey(siteEntry('a.org'))).not.toBe(entryKey(siteEntry('=a.org')))
  })

  it('names a route by its first entry', () => {
    const route = { apps: ['C:\\a.exe'], sites: ['x.org', 'y.org'] }
    expect(routeEntries(route).map((e) => e.text)).toEqual([
      'a.exe',
      'x.org',
      'y.org',
    ])
    expect(routeTitle(route)).toBe('a.exe +2')
    expect(routeTitle({ sites: ['x.org'] })).toBe('x.org')
    expect(routeTitle({})).toBe('')
  })
})

describe('splitRouteInput', () => {
  it('splits on newlines, spaces, commas and semicolons', () => {
    expect(splitRouteInput('a.org, b.org;c.org  d.org\r\ne.org\n\n')).toEqual([
      'a.org',
      'b.org',
      'c.org',
      'd.org',
      'e.org',
    ])
  })

  it('keeps mihomo rules and paths whole', () => {
    expect(
      splitRouteInput(
        'DOMAIN-SUFFIX,a.org,Proxy\nC:\\Program Files\\b.exe\nprocess-name,c.exe,DIRECT',
      ),
    ).toEqual([
      'DOMAIN-SUFFIX,a.org,Proxy',
      'C:\\Program Files\\b.exe',
      'process-name,c.exe,DIRECT',
    ])
  })
})

describe('baseDomain', () => {
  it('finds the site a host belongs to', () => {
    expect(baseDomain('cdn1.discordapp.com')).toBe('discordapp.com')
    expect(baseDomain('r1---sn-abc.googlevideo.com')).toBe('googlevideo.com')
    expect(baseDomain('example.com')).toBe('example.com')
    expect(baseDomain('localhost')).toBe('localhost')
    expect(baseDomain('www.bbc.co.uk')).toBe('bbc.co.uk')
    expect(baseDomain('a.b.com.ru')).toBe('b.com.ru')
    expect(baseDomain('Sub.Example.COM.')).toBe('example.com')
    expect(baseDomain('1.2.3.4')).toBe('1.2.3.4')
    expect(baseDomain('2001:db8::1')).toBe('2001:db8::1')
  })
})

describe('services', () => {
  const catalog = {
    geosite: [
      'discord',
      'discord-extra',
      'openai',
      'telegram',
      'youtube',
      'zzz',
    ],
    geoip: ['ru', 'telegram'],
  }

  it('offers the popular ones the database has', () => {
    expect(suggestServices(catalog, '')).toEqual([
      'youtube',
      'discord',
      'telegram',
      'openai',
    ])
    expect(suggestServices(null, '')).toEqual([])
    expect(suggestServices(catalog, '', 2)).toEqual(['youtube', 'discord'])
  })

  it('searches by id and by name, popular ones first', () => {
    expect(suggestServices(catalog, 'disc')).toEqual([
      'discord',
      'discord-extra',
    ])
    expect(suggestServices(catalog, 'chatgpt')).toEqual(['openai'])
    expect(suggestServices(catalog, 'zz')).toEqual(['zzz'])
    expect(suggestServices(catalog, 'nothing')).toEqual([])
  })

  it('adds the IP addresses of a service, not of a country with the same code', () => {
    expect(serviceEntries('telegram', catalog).map((e) => e.value)).toEqual([
      'geosite:telegram',
      'geoip:telegram',
    ])
    expect(serviceEntries('discord', catalog).map((e) => e.value)).toEqual([
      'geosite:discord',
    ])
    expect(
      serviceEntries('ru', { geosite: ['ru'], geoip: ['ru'] }).map(
        (e) => e.value,
      ),
    ).toEqual(['geosite:ru'])
  })

  it('names known services', () => {
    expect(serviceName('openai')).toBe('ChatGPT')
    expect(serviceName('zzz')).toBe('zzz')
  })
})
