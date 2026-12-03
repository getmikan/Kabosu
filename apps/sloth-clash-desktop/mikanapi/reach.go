package mikanapi

// MaxReachResults is the most servers one reach report may tell of.
const MaxReachResults = 256

// Outcome is how one check of a server ended, in the words of the panel (mikan
// internal/panel/devreport.Outcome). A failure the panel has no word for counts as Other.
type Outcome string

const (
	OK      Outcome = "ok"      // it got through
	Timeout Outcome = "timeout" // no answer in time: the packets are dropped on the way
	Reset   Outcome = "reset"   // the connection was cut once it began
	Refused Outcome = "refused" // the port refused the connection
	TLS     Outcome = "tls"     // the TLS (REALITY) handshake failed
	DNS     Outcome = "dns"     // the server's name did not resolve
	Other   Outcome = "other"   // any other failure
)

// Network is where the device is, as its system tells without a location permission and
// without anything personal (mikan internal/panel/devreport.RawNetwork). The panel takes the
// operator from MCC-MNC, else from the provider's ASN, else from the operator's name; with
// none of them it drops the country and the region too. MCC and MNC go only when the checks
// ran over a cellular network: they name the mobile network even while the data go over
// Wi-Fi. Never an address or an identifier. Every field may be empty; the desktop app knows
// no operator and sends no network at all.
type Network struct {
	MCC      string `json:"mcc,omitempty"`      // mobile country code, 3 digits
	MNC      string `json:"mnc,omitempty"`      // mobile network code, 2 or 3 digits
	ASN      int64  `json:"asn,omitempty"`      // the provider's autonomous system, on Wi-Fi or Ethernet
	Operator string `json:"operator,omitempty"` // the operator's or the provider's name
	Country  string `json:"country,omitempty"`  // ISO 3166-1 alpha-2
	Region   string `json:"region,omitempty"`   // ISO 3166-2 subdivision, "RU-MOW"
}

// ReachResult is the check of one server of the profile.
type ReachResult struct {
	Proxy  string `json:"proxy"` // the server's name in the profile, as the subscription gave it
	Server string `json:"server"`
	Port   int    `json:"port"`
	// SNI is the TLS name the check sent. The panel skips the result of a server whose
	// profile entry gives one (servername or sni) without it; "" for a server it gives none.
	SNI    string  `json:"sni,omitempty"`
	Result Outcome `json:"result"`
	Ms     int     `json:"ms,omitempty"` // with OK: the latency in milliseconds
}

// ReachReport is a batch of checks (POST reach), all made against one profile: each server
// at most once, at most MaxReachResults of them.
type ReachReport struct {
	Network *Network `json:"network,omitempty"`
	// ProfileAt is when the app got the profile the checks ran against, unix seconds: the
	// Date of the subscription answer that brought it (the panel's clock), the device's
	// clock at the fetch only when that answer had none. The panel counts a server it
	// changed after it as stale, and refuses a report without it or with one more than 10
	// minutes ahead of its clock (400).
	ProfileAt int64         `json:"profile_at"`
	Results   []ReachResult `json:"results"`
}

// ReachAnswer is the panel's answer to a reach report.
type ReachAnswer struct {
	Accepted int `json:"accepted"`
	// Stale > 0: the app's profile is older than the panel's (a server's address, port or
	// name differs, or the panel changed the server after ProfileAt): fetch the subscription
	// again.
	Stale   int  `json:"stale"`
	Ignored int  `json:"ignored"`
	Counted bool `json:"counted"`
	// Next is how many seconds to wait before the next report.
	Next int `json:"next"`
}
