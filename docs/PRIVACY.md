# Privacy policy

Kabosu has no accounts of its own, no analytics, telemetry, advertising or crash reporting. The Kabosu project runs no server that collects data about you. Profiles, settings and logs stay on your computer.

The app does make network requests, listed below. Any server it contacts sees the IP address the request comes from.

## Requests the app makes

| When | Contacted | What is sent | How to stop it |
| --- | --- | --- | --- |
| You add a subscription, and on every refresh (automatic by default) | The subscription address you entered | The app and its version and the features it supports (`X-Mikan-App`, `X-Mikan-Features`), the operating system and its version, the device model, and a hardware ID (`x-hwid`) | Hardware ID: **Advanced → Device identity → Send HWID with subscription requests**. Automatic refresh: the profile's auto-update setting. The other fields are always sent |
| Your provider moves the subscription (`X-Subscription-Url`), or the address fails and the provider named a spare one (`X-Subscription-Fallback-Url`) | The new or the spare address (https only) | The same as a subscription refresh | Remove the profile |
| With a subscription from a mikan panel | That panel | The account and the devices of the subscription, which the app reads; while connected, a question whether the servers changed; reach reports (below); a problem report only when you send one: your text and, unless you untick it, the recent app and core logs, cleaned on your computer of subscription links, tokens, UUIDs, passwords and keys, and shown to you before sending | Reach reports: **Settings → Profiles & data → Report which servers get through**. The rest happens only with a subscription from a mikan panel |
| While connected: after connecting, and about every 45 seconds while the Home screen is open | `api.ipify.org` | A request through the active connection, to learn your exit IP. In Rule mode also a direct request, which can reveal your real IP | Turn off **Show exit IP and country flags** in **Settings → General**, or untick it in the Windows installer |
| Together with the check above | `ipwho.is` | The exit IP and, in Rule mode, the directly detected IP, to look up the country and city. This request does not use the app's proxy port, so in Proxy mode it can reveal your real IP | The same switch |
| When a country flag is shown | `flagcdn.com` | The country code, as part of the image address | The same switch: the app then shows the flag as an emoji |
| Your provider names images: a logo (`X-Brand-Desktop-Logo-URL`) or icons of proxy groups in the profile | The addresses the provider gave | A plain image request | Depends on your provider |
| Background update check (on by default), and when you install an update | GitHub (`api.github.com` and release downloads of `getmikan/Kabosu`) | The app version | Turn off **Automatic updates** in **Settings**. Manual checks still contact GitHub |
| Latency and availability checks | The test address, `cp.cloudflare.com` by default, `www.gstatic.com` or one set by your profile | A plain web request, normally through the tested proxy | Depends on your profile |
| You enable the corporate VPN feature (off by default) | GitHub, then your VPN gateway | A component download, then whatever your gateway requires to sign in | Do not enable the feature |

Reach reports tell a mikan panel which of the subscription's servers got through: each server's name, address, port, SNI, outcome and latency, and when Kabosu got the profile it checked. They hold no address of yours and nothing about your network, and go with the same headers as a subscription refresh. Kabosu makes them after delay tests (yours, and those the core runs on its own while connected) and when a connection to a server fails, at most every 15 minutes or as the panel asks. They are on by default.

The hardware ID is a SHA-256 hash of a machine identifier. It is the same for every subscription on that computer, so providers can use it to recognise the device. It is sent by default because many providers require it.

## Your traffic and DNS

Once connected, your traffic is routed by the profile you chose. The proxy servers in it are run by your provider, not by this project, and the provider's own privacy policy applies.

DNS queries go to the resolvers set in your profile. If it sets none, the app uses public resolvers: Cloudflare (`1.1.1.1`) and Google (`8.8.8.8`). A profile can also make the core download rule lists or geo databases from addresses it specifies.

## Windows installer

The installer shows a short version of this policy and lets you untick **Show exit IP and country flags** before the app first starts.

If they are missing, the installer downloads the Microsoft Visual C++ runtime and the Microsoft Edge WebView2 runtime from Microsoft. The app's interface runs in WebView2, which is covered by the [Microsoft privacy statement](https://privacy.microsoft.com/privacystatement).

## Third-party services

Privacy information for the services named above: [ipify](https://www.ipify.org/), [ipwho.is](https://ipwhois.io/), [Flagpedia / flagcdn](https://flagpedia.net/), [GitHub](https://docs.github.com/site-policy/privacy-policies/github-general-privacy-statement), [Cloudflare](https://www.cloudflare.com/privacypolicy/), [Google](https://policies.google.com/privacy).

## Removing your data

On Windows, select **Remove user data** in the uninstaller. It deletes the profiles, runtime files and logs. On macOS and Linux, delete the `SlothClash` folder in `~/Library/Application Support` or `~/.config`.

## Questions

Write to the [Mikan Telegram channel](https://t.me/mikanvpn). Please do not include subscription links or other secrets.
