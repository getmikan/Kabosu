package main

import (
	"reflect"
	"slices"
	"strings"
)

// AppRoutingState mirrors routing problems and proxy measurements for the UI.
type AppRoutingState struct {
	// Issues: what the last generated config could not honour.
	Issues []AppRoutingIssue `json:"issues,omitempty"`
	// Down: the user's proxies that failed their last check. Their routes stay
	// blocked: a route has no fallback.
	Down []AppRoutingProxyDown `json:"down,omitempty"`
	// Delays: the last measured delay in milliseconds, by proxy ID.
	Delays map[string]int `json:"delays,omitempty"`
}

// AppRoutingProxyDown is a proxy that failed its check, with the routes it
// blocks.
type AppRoutingProxyDown struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Error  string   `json:"error"`
	Routes []string `json:"routes,omitempty"`
}

// syncAppRoutingIssues publishes what the last config write reported.
func (a *App) syncAppRoutingIssues() {
	issues := currentAppRoutingIssues()
	a.mu.Lock()
	changed := !slices.Equal(a.state.AppRouting.Issues, issues)
	a.state.AppRouting.Issues = issues
	a.mu.Unlock()
	if changed {
		a.emitAppStateChanged()
	}
}

// CheckCustomProxies tests all of the user's proxies; the Routes screen's button.
func (a *App) CheckCustomProxies() AppRoutingState {
	return a.checkCustomProxies(true)
}

// checkCustomProxies measures the user's proxies. The runtime supervisor's tick
// only tests the ones routes use, and keeps what it last knew about the others.
func (a *App) checkCustomProxies(all bool) AppRoutingState {
	a.mu.RLock()
	connected := a.state.Connection.Status == ConnConnected
	previous := a.state.AppRouting
	a.mu.RUnlock()

	var down []AppRoutingProxyDown
	var delays map[string]int
	if connected {
		settings := currentDesktopPrefs().AppRouting
		delays = map[string]int{}
		for _, p := range settings.Proxies {
			routes := routesUsingProxy(settings.Routes, p.ID)
			if !all && len(routes) == 0 {
				if delay, ok := previous.Delays[p.ID]; ok {
					delays[p.ID] = delay
				}
				if i := slices.IndexFunc(previous.Down, func(d AppRoutingProxyDown) bool { return d.ID == p.ID }); i >= 0 {
					down = append(down, previous.Down[i])
				}
				continue
			}
			delay, err := a.TestProxyDelay(customProxyConfigName(p))
			if err != nil {
				down = append(down, AppRoutingProxyDown{ID: p.ID, Name: p.Name, Error: strings.TrimSpace(err.Error()), Routes: routes})
				continue
			}
			delays[p.ID] = delay
		}
	}

	a.mu.Lock()
	changed := !reflect.DeepEqual(a.state.AppRouting.Down, down) || !reflect.DeepEqual(a.state.AppRouting.Delays, delays)
	a.state.AppRouting.Down = down
	a.state.AppRouting.Delays = delays
	state := a.state.AppRouting
	a.mu.Unlock()
	if changed {
		a.emitAppStateChanged()
	}
	return state
}

// routesUsingProxy names the enabled routes whose target is the given proxy.
func routesUsingProxy(routes []Route, proxyID string) []string {
	var labels []string
	for _, r := range routes {
		if !r.Disabled && r.Target == routeTargetProxyPrefix+proxyID {
			labels = append(labels, routeLabel(r))
		}
	}
	return labels
}
