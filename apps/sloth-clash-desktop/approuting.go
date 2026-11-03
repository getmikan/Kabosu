package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	wailsrt "github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/zalando/go-keyring"

	"SlothClashDesktop/sharelink"
)

// Routing: the user's own proxies and routes. A route sends applications and
// sites to one target: one of those proxies, a subscription server or group,
// DIRECT or REJECT. The proxies join the runtime config's `proxies:`, the routes
// become rules in front of the subscription's rules (applyAppRoutingOverlay). A
// route to a proxy that is down stays blocked on purpose: the rule has no
// fallback, and the app reports the proxy as down instead
// (approuting_health.go).

// AppRoutingSettings is the routing section of prefs.json.
type AppRoutingSettings struct {
	Proxies []CustomProxy `json:"proxies,omitempty"`
	// Routes apply in this order, and the first one that matches wins.
	Routes []Route `json:"routes,omitempty"`
}

// CustomProxy is one of the user's own proxies. Its password or share link is
// not stored here but in the OS keychain under the proxy's ID (proxySecrets).
type CustomProxy struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Type is socks5 or http, or the protocol of a share link (vless, vmess, ss,
	// trojan, hysteria2, tuic).
	Type     string `json:"type"`
	Server   string `json:"server"`
	Port     int    `json:"port"`
	Username string `json:"username,omitempty"`
	// ViaVPN dials the proxy through the main VPN group (mihomo
	// dialer-proxy), so the network only ever sees VPN traffic.
	// nil OR true → on (default); false → straight to the proxy.
	ViaVPN *bool `json:"viaVpn,omitempty"`
}

// IsViaVPN reports whether the proxy is reached through the VPN.
func (p CustomProxy) IsViaVPN() bool {
	return p.ViaVPN == nil || *p.ViaVPN
}

// IsLink reports whether the keychain holds a share link rather than a password.
func (p CustomProxy) IsLink() bool {
	return customProxyLinkTypes[p.Type]
}

// Route sends what it matches to Target.
type Route struct {
	ID string `json:"id"`
	// Apps are full executable paths or bare process names.
	Apps []string `json:"apps,omitempty"`
	// Sites are domains, services and addresses as parseRouteSite reads them.
	Sites []string `json:"sites,omitempty"`
	// SitesInApps narrows a route that has both to these sites inside these
	// apps. Off, either one matches.
	SitesInApps bool `json:"sitesInApps,omitempty"`
	// Disabled keeps the route in the list without applying it.
	Disabled bool `json:"disabled,omitempty"`
	// Target is "proxy:<custom proxy id>", "server:<subscription proxy or
	// group name>", "direct" or "reject".
	Target string `json:"target"`
}

// UnmarshalJSON also reads routes saved before sites, with one `process` each;
// they move to the new shape on the next save.
func (r *Route) UnmarshalJSON(data []byte) error {
	type plain Route
	var raw struct {
		plain
		Process string `json:"process"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*r = Route(raw.plain)
	if p := strings.TrimSpace(raw.Process); p != "" && len(r.Apps) == 0 {
		r.Apps = []string{p}
	}
	return nil
}

const (
	routeTargetDirect       = "direct"
	routeTargetReject       = "reject"
	routeTargetProxyPrefix  = "proxy:"
	routeTargetServerPrefix = "server:"

	// customProxyFromLink is the Type SaveCustomProxy takes to read the proxy
	// from the share link it is given.
	customProxyFromLink = "link"

	// customProxyNamePrefix keeps the user's proxies apart from subscription
	// nodes of the same name in the runtime config.
	customProxyNamePrefix = "👤 "
)

// customProxyLinkTypes are the protocols sharelink.ParseLink produces.
var customProxyLinkTypes = map[string]bool{
	"vless": true, "vmess": true, "ss": true, "trojan": true, "hysteria2": true, "tuic": true,
}

var errAppRoutingInvalid = errors.New("invalid routing entry")

func newAppRoutingID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// cleanRuleField drops what would break a mihomo rule line: the rule parser
// splits on commas. A name also serves as a rule target next to logic rules,
// where only parentheses that pair up are safe.
func cleanRuleField(v string) string {
	v = strings.TrimSpace(strings.ReplaceAll(v, ",", " "))
	if !parensBalanced(v) {
		v = strings.TrimSpace(strings.NewReplacer("(", " ", ")", " ").Replace(v))
	}
	return v
}

// normalizeCustomProxy validates a proxy coming from the UI.
func normalizeCustomProxy(p CustomProxy) (CustomProxy, error) {
	p.Name = cleanRuleField(p.Name)
	p.Type = strings.ToLower(strings.TrimSpace(p.Type))
	p.Server = strings.TrimSpace(p.Server)
	p.Username = strings.TrimSpace(p.Username)
	if strings.HasPrefix(p.Server, "[") && strings.HasSuffix(p.Server, "]") {
		p.Server = strings.TrimSuffix(strings.TrimPrefix(p.Server, "["), "]")
	}
	switch {
	case p.Name == "":
		return p, fmt.Errorf("%w: the proxy needs a name", errAppRoutingInvalid)
	case p.Type != "socks5" && p.Type != "http" && !customProxyLinkTypes[p.Type]:
		return p, fmt.Errorf("%w: unknown proxy type %q", errAppRoutingInvalid, p.Type)
	case p.Server == "" || strings.ContainsAny(p.Server, " /@:") && net.ParseIP(p.Server) == nil:
		return p, fmt.Errorf("%w: bad proxy server %q", errAppRoutingInvalid, p.Server)
	case p.Port < 1 || p.Port > 65535:
		return p, fmt.Errorf("%w: proxy port must be 1-65535", errAppRoutingInvalid)
	}
	if p.ID == "" {
		p.ID = newAppRoutingID()
	}
	return p, nil
}

// routeAppValid rejects what would break a rule line.
func routeAppValid(app string) bool {
	return strings.TrimSpace(app) != "" && !strings.ContainsAny(app, ",\r\n")
}

// normalizeRoute validates a route coming from the UI against the current
// proxies and, when geoKnown is given, the geo databases.
func normalizeRoute(r Route, proxies []CustomProxy, geoKnown func(db, name string) bool) (Route, error) {
	r.Target = strings.TrimSpace(r.Target)
	apps := make([]string, 0, len(r.Apps))
	for _, app := range r.Apps {
		app = strings.TrimSpace(app)
		if app == "" {
			continue
		}
		if !routeAppValid(app) {
			return r, fmt.Errorf("%w: bad application %q", errAppRoutingInvalid, app)
		}
		if !slices.ContainsFunc(apps, func(o string) bool { return strings.EqualFold(o, app) }) {
			apps = append(apps, app)
		}
	}
	sites := make([]string, 0, len(r.Sites))
	for _, raw := range r.Sites {
		site, err := parseRouteSite(raw)
		if err != nil {
			return r, fmt.Errorf("%w: %v", errAppRoutingInvalid, err)
		}
		if db := site.geoDB(); db != "" && geoKnown != nil && !geoKnown(db, site.value) {
			return r, fmt.Errorf("%w: %q is not in %s", errAppRoutingInvalid, site.value, db)
		}
		if s := site.String(); !slices.Contains(sites, s) {
			sites = append(sites, s)
		}
	}
	if len(apps)+len(sites) == 0 {
		return r, fmt.Errorf("%w: pick an application or a site", errAppRoutingInvalid)
	}
	r.Apps, r.Sites = apps, sites
	r.SitesInApps = r.SitesInApps && len(apps) > 0 && len(sites) > 0
	if r.SitesInApps {
		for _, app := range apps {
			if !parensBalanced(app) {
				return r, fmt.Errorf("%w: unbalanced parentheses in %q", errAppRoutingInvalid, app)
			}
		}
	}
	switch {
	case r.Target == routeTargetDirect, r.Target == routeTargetReject:
	case strings.HasPrefix(r.Target, routeTargetProxyPrefix):
		if _, ok := findCustomProxy(proxies, strings.TrimPrefix(r.Target, routeTargetProxyPrefix)); !ok {
			return r, fmt.Errorf("%w: that proxy no longer exists", errAppRoutingInvalid)
		}
	case strings.HasPrefix(r.Target, routeTargetServerPrefix):
		name := strings.TrimPrefix(r.Target, routeTargetServerPrefix)
		if strings.TrimSpace(name) == "" || strings.Contains(name, ",") {
			return r, fmt.Errorf("%w: pick a server", errAppRoutingInvalid)
		}
	default:
		return r, fmt.Errorf("%w: unknown route %q", errAppRoutingInvalid, r.Target)
	}
	if r.ID == "" {
		r.ID = newAppRoutingID()
	}
	return r, nil
}

// routeLabel names a route in issues and notifications: its first app or site.
func routeLabel(r Route) string {
	label := ""
	switch {
	case len(r.Apps) > 0:
		label = filepath.Base(strings.ReplaceAll(r.Apps[0], `\`, "/"))
	case len(r.Sites) > 0:
		label = r.Sites[0]
	}
	if more := len(r.Apps) + len(r.Sites) - 1; more > 0 {
		label += " +" + strconv.Itoa(more)
	}
	return label
}

func findCustomProxy(proxies []CustomProxy, id string) (CustomProxy, bool) {
	for _, p := range proxies {
		if p.ID == id {
			return p, true
		}
	}
	return CustomProxy{}, false
}

// customProxyConfigName is the proxy's name in the runtime config.
func customProxyConfigName(p CustomProxy) string {
	return customProxyNamePrefix + p.Name
}

// customProxyFromShareLink fills a proxy from a share link, leaving what the
// caller has already chosen: its ID, and its name unless that is empty.
func customProxyFromShareLink(p CustomProxy, link string) (CustomProxy, error) {
	parsed, err := sharelink.ParseLink(link)
	if err != nil {
		return p, fmt.Errorf("%w: not a proxy link", errAppRoutingInvalid)
	}
	p.Type, _ = parsed["type"].(string)
	p.Server, _ = parsed["server"].(string)
	p.Port, _ = parsed["port"].(int)
	p.Username = ""
	if strings.TrimSpace(p.Name) == "" {
		p.Name, _ = parsed["name"].(string)
	}
	return p, nil
}

// proxyFromLine reads one proxy as people paste it: a share link,
// socks5://user:pass@host:port, http://host:port, bare host:port or the shop
// format host:port:user:pass. secret is what belongs in the keychain.
func proxyFromLine(line string) (p CustomProxy, secret string, err error) {
	if sharelink.HasSupportedScheme(line) {
		p, err = customProxyFromShareLink(CustomProxy{}, line)
		return p, line, err
	}
	bad := fmt.Errorf("%w: not a proxy link", errAppRoutingInvalid)
	p.Type = "socks5"
	if scheme, rest, ok := strings.Cut(line, "://"); ok {
		switch strings.ToLower(scheme) {
		case "socks5", "socks5h", "socks":
		case "http":
			p.Type = "http"
		default:
			return p, "", bad
		}
		rest, _, _ = strings.Cut(rest, "/")
		hostPort := rest
		if at := strings.LastIndex(rest, "@"); at >= 0 {
			user, pass, _ := strings.Cut(rest[:at], ":")
			hostPort = rest[at+1:]
			p.Username, _ = url.PathUnescape(user)
			secret, _ = url.PathUnescape(pass)
		}
		host, port, err := net.SplitHostPort(hostPort)
		if err != nil {
			return p, "", bad
		}
		p.Server = host
		p.Port, _ = strconv.Atoi(port)
	} else {
		parts := strings.Split(line, ":")
		if len(parts) != 2 && len(parts) != 4 {
			return p, "", bad
		}
		p.Server = parts[0]
		p.Port, _ = strconv.Atoi(parts[1])
		if len(parts) == 4 {
			p.Username, secret = parts[2], parts[3]
		}
	}
	p.Name = p.Server
	return p, secret, nil
}

// uniqueCustomProxyName numbers a name the list already has, for imports that
// nobody is asked to name.
func uniqueCustomProxyName(name string, proxies []CustomProxy) string {
	taken := func(n string) bool {
		return slices.ContainsFunc(proxies, func(p CustomProxy) bool { return p.Name == n })
	}
	unique := name
	for i := 2; taken(unique); i++ {
		unique = name + " " + strconv.Itoa(i)
	}
	return unique
}

// GetAppRouting is the Wails getter for the Routes screen.
func (a *App) GetAppRouting() AppRoutingSettings {
	_ = a
	return currentDesktopPrefs().AppRouting
}

// SaveCustomProxy adds or updates one of the user's proxies. secret is the
// password of a socks5/http proxy or the share link of Type "link". Non-empty,
// it replaces the stored one; empty, it keeps it. A socks5/http proxy without a
// username has none.
func (a *App) SaveCustomProxy(p CustomProxy, secret string) (AppRoutingSettings, error) {
	current := currentDesktopPrefs().AppRouting
	var err error
	if p.Type == customProxyFromLink {
		// A name the link brought is not worth refusing a duplicate over.
		named := strings.TrimSpace(p.Name) != ""
		if p, err = customProxyFromShareLink(p, secret); err != nil {
			return current, err
		}
		if !named {
			p.Name = uniqueCustomProxyName(cleanRuleField(p.Name), current.Proxies)
		}
	}
	if p, err = normalizeCustomProxy(p); err != nil {
		return current, err
	}
	for _, other := range current.Proxies {
		if other.ID != p.ID && other.Name == p.Name {
			return current, fmt.Errorf("%w: a proxy named %q already exists", errAppRoutingInvalid, p.Name)
		}
	}
	existing, known := findCustomProxy(current.Proxies, p.ID)
	switch {
	case p.IsLink() && secret == "" && !known:
		return current, fmt.Errorf("%w: not a proxy link", errAppRoutingInvalid)
	case !p.IsLink() && p.Username == "", !p.IsLink() && secret == "" && existing.IsLink():
		err = appRoutingSecrets.Delete(p.ID)
	case secret != "":
		err = appRoutingSecrets.Set(p.ID, secret)
	}
	if err != nil {
		return current, fmt.Errorf("system keychain: %w", err)
	}
	return a.updateAppRouting(func(s *AppRoutingSettings) {
		for i := range s.Proxies {
			if s.Proxies[i].ID == p.ID {
				s.Proxies[i] = p
				return
			}
		}
		s.Proxies = append(s.Proxies, p)
	})
}

// ProxyImport is what ImportProxies did with the pasted text.
type ProxyImport struct {
	Settings AppRoutingSettings `json:"settings"`
	// Added names the new proxies; Skipped holds the lines it could not read.
	Added   []string `json:"added,omitempty"`
	Skipped []string `json:"skipped,omitempty"`
}

// ImportProxies adds every proxy it can read from pasted lines in one change, so
// a long list reloads the core once.
func (a *App) ImportProxies(text string, viaVPN bool) (ProxyImport, error) {
	current := currentDesktopPrefs().AppRouting
	if !strings.Contains(text, "://") {
		// A subscription's base64 envelope; it never holds a scheme undecoded.
		if decoded := sharelink.DecodeBase64Block(text); sharelink.LooksLikeShareLinks(decoded) {
			text = decoded
		}
	}
	result := ProxyImport{Settings: current}
	var added []CustomProxy
	rollback := func() {
		for _, p := range added {
			_ = appRoutingSecrets.Delete(p.ID)
		}
	}
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		p, secret, err := proxyFromLine(line)
		if err == nil {
			p.ViaVPN = &viaVPN
			p.Name = uniqueCustomProxyName(cleanRuleField(p.Name), append(slices.Clone(current.Proxies), added...))
			p, err = normalizeCustomProxy(p)
		}
		if err != nil {
			result.Skipped = append(result.Skipped, line)
			continue
		}
		if secret != "" {
			if err := appRoutingSecrets.Set(p.ID, secret); err != nil {
				rollback()
				return result, fmt.Errorf("system keychain: %w", err)
			}
		}
		added = append(added, p)
		result.Added = append(result.Added, p.Name)
	}
	if len(added) == 0 {
		return result, nil
	}
	settings, err := a.updateAppRouting(func(s *AppRoutingSettings) {
		s.Proxies = append(s.Proxies, added...)
	})
	if err != nil {
		rollback()
		return result, err
	}
	result.Settings = settings
	return result, nil
}

// DeleteCustomProxy removes a proxy and the routes that use it.
func (a *App) DeleteCustomProxy(id string) (AppRoutingSettings, error) {
	if err := appRoutingSecrets.Delete(id); err != nil {
		return currentDesktopPrefs().AppRouting, fmt.Errorf("system keychain: %w", err)
	}
	return a.updateAppRouting(func(s *AppRoutingSettings) {
		s.Proxies = slices.DeleteFunc(s.Proxies, func(p CustomProxy) bool { return p.ID == id })
		s.Routes = slices.DeleteFunc(s.Routes, func(r Route) bool { return r.Target == routeTargetProxyPrefix+id })
	})
}

// SaveRoute adds or updates a route. A new route goes to the top: it was made to
// change what happens now, and the first route that matches wins.
func (a *App) SaveRoute(r Route) (AppRoutingSettings, error) {
	current := currentDesktopPrefs().AppRouting
	r, err := normalizeRoute(r, current.Proxies, a.geoKnown)
	if err != nil {
		return current, err
	}
	return a.updateAppRouting(func(s *AppRoutingSettings) {
		for i := range s.Routes {
			if s.Routes[i].ID == r.ID {
				s.Routes[i] = r
				return
			}
		}
		s.Routes = slices.Insert(s.Routes, 0, r)
	})
}

// DeleteRoute removes a route; what it matched follows the profile's rules
// again.
func (a *App) DeleteRoute(id string) (AppRoutingSettings, error) {
	return a.updateAppRouting(func(s *AppRoutingSettings) {
		s.Routes = slices.DeleteFunc(s.Routes, func(r Route) bool { return r.ID == id })
	})
}

// MoveRoute moves a route one place up (delta < 0) or down (delta > 0).
func (a *App) MoveRoute(id string, delta int) (AppRoutingSettings, error) {
	return a.updateAppRouting(func(s *AppRoutingSettings) {
		i := slices.IndexFunc(s.Routes, func(r Route) bool { return r.ID == id })
		if i < 0 || delta == 0 {
			return
		}
		j := i + 1
		if delta < 0 {
			j = i - 1
		}
		if j >= 0 && j < len(s.Routes) {
			s.Routes[i], s.Routes[j] = s.Routes[j], s.Routes[i]
		}
	})
}

// SetRouteEnabled turns a route on or off without forgetting it.
func (a *App) SetRouteEnabled(id string, enabled bool) (AppRoutingSettings, error) {
	return a.updateAppRouting(func(s *AppRoutingSettings) {
		for i := range s.Routes {
			if s.Routes[i].ID == id {
				s.Routes[i].Disabled = !enabled
			}
		}
	})
}

// updateAppRouting saves an edit of the routing prefs and re-applies the
// config to a connected core, closing open connections so the routes take
// effect on live traffic, not only on new connections.
func (a *App) updateAppRouting(edit func(*AppRoutingSettings)) (AppRoutingSettings, error) {
	prefsMu.Lock()
	next := AppRoutingSettings{
		Proxies: slices.Clone(prefsCurrent.AppRouting.Proxies),
		Routes:  slices.Clone(prefsCurrent.AppRouting.Routes),
	}
	edit(&next)
	prefsCurrent.AppRouting = next
	err := saveDesktopPrefsLocked(prefsCurrent)
	prefsMu.Unlock()
	if err != nil {
		return next, err
	}

	a.mu.RLock()
	connected := a.state.Connection.Status == ConnConnected && a.state.Profile.ActiveProfileID != ""
	a.mu.RUnlock()
	if connected {
		a.reconnectFlushConns.Store(true)
		go a.reconnectActiveProfile()
	}
	return next, nil
}

// RunningApp is a running executable the user can route.
type RunningApp struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// ListRunningApps lists the executables of the running processes, without
// system ones and without Kabosu itself.
func (a *App) ListRunningApps() ([]RunningApp, error) {
	_ = a
	return runningApps()
}

// PickAppExecutable opens the system file dialog for an application binary;
// "" when the user cancels.
func (a *App) PickAppExecutable(title string) (string, error) {
	opts := wailsrt.OpenDialogOptions{Title: title}
	if runtime.GOOS == "windows" {
		opts.Filters = []wailsrt.FileFilter{{DisplayName: "*.exe", Pattern: "*.exe"}}
	}
	return wailsrt.OpenFileDialog(a.ctx, opts)
}

// appRoutingSecrets is where the proxy secrets live; tests swap it.
var appRoutingSecrets proxySecrets = keyringProxySecrets{}

// proxySecrets keeps the user's proxy passwords and share links out of
// prefs.json and logs.
type proxySecrets interface {
	Get(proxyID string) (string, error)
	Set(proxyID, secret string) error
	Delete(proxyID string) error
}

const proxySecretsService = "SlothClash.proxies"

// keyringProxySecrets stores secrets in the OS keychain (Windows Credential
// Manager / macOS Keychain / Linux Secret Service).
type keyringProxySecrets struct{}

func (keyringProxySecrets) Get(proxyID string) (string, error) {
	secret, err := keyring.Get(proxySecretsService, proxyID)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return secret, err
}

func (keyringProxySecrets) Set(proxyID, secret string) error {
	return keyring.Set(proxySecretsService, proxyID, secret)
}

func (keyringProxySecrets) Delete(proxyID string) error {
	err := keyring.Delete(proxySecretsService, proxyID)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
