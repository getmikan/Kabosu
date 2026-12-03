package mikanapi

import "time"

// State is the subscription as the panel shows it to its app (GET state): the term, the
// traffic, the plan, the devices, the balance and where to renew. A field the panel has nothing
// for is absent, and the app hides it; a field this version does not know is ignored. The JSON
// names are the panel's (mikan internal/panel/subsrc/app_state.go).
type State struct {
	Name       string `json:"name"`
	Brand      string `json:"brand"`
	SupportURL string `json:"support_url,omitempty"`
	// State is what the subscription can do now: active, expiring, limited, expired, disabled.
	State     string     `json:"state"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"` // absent: it never ends
	ResetsAt  *time.Time `json:"resets_at,omitempty"`  // the traffic's next reset; absent: none
	Traffic   Traffic    `json:"traffic"`
	Plan      *Plan      `json:"plan,omitempty"`
	// SpeedLimit is the cap of each direction in Mbit/s; 0: no cap.
	SpeedLimit int64   `json:"speed_limit,omitempty"`
	Devices    Devices `json:"devices"`
	// Balance is the internal balance of the Telegram account the subscription is linked to,
	// while the panel keeps balances.
	Balance *Balance `json:"balance,omitempty"`
	// Renew is where the subscriber renews or buys more; absent: nowhere the panel knows of.
	Renew *Renew `json:"renew,omitempty"`
	// PaymentAccess is what is left of an expired subscription's renewal access: the profile then
	// holds the one server that reaches the payment pages.
	PaymentAccess *PaymentAccess `json:"payment_access,omitempty"`
	// Reports: the panel takes problem reports (POST report).
	Reports bool `json:"reports"`
}

// The states of a subscription (State.State).
const (
	StateActive   = "active"
	StateExpiring = "expiring"
	StateLimited  = "limited"
	StateExpired  = "expired"
	StateDisabled = "disabled"
)

// Traffic is the subscription's main traffic in bytes.
type Traffic struct {
	Up    int64  `json:"up"`
	Down  int64  `json:"down"`
	Limit *int64 `json:"limit,omitempty"` // absent: unlimited
	// Extra is what is left in traffic packages, spent after Limit.
	Extra int64 `json:"extra,omitempty"`
	// Left is what is left of Limit and Extra; -1: unlimited.
	Left int64 `json:"left"`
}

// Plan is the subscription's tariff.
type Plan struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Devices are the subscription's bound devices and the subscriber's rules of unbinding them.
type Devices struct {
	// Binding: the panel binds devices; without it List is empty and unbinding means nothing.
	Binding bool `json:"binding"`
	Limit   int  `json:"limit"` // 0: no limit
	// Mode is how Limit counts: "bound" devices, or the ones "online" at once.
	Mode   string   `json:"mode"`
	List   []Device `json:"list"`
	Unbind Unbind   `json:"unbind"`
}

// Device is a bound device of the subscription.
type Device struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"` // the device's own name; "": show the model and the system
	OS        string    `json:"os"`
	OSVersion string    `json:"os_version"`
	Model     string    `json:"model"`
	App       string    `json:"app"`    // the app's User-Agent as the panel saw it
	Shared    bool      `json:"shared"` // apps that send no device id, seated together
	CreatedAt time.Time `json:"created_at"`
	LastSeen  time.Time `json:"last_seen"`
	Used      int64     `json:"used,omitempty"` // bytes both ways since it was bound
	// This marks the device that asks (its X-Hwid); never set while the app sends none.
	This bool `json:"this,omitempty"`
}

// Unbind is how the subscriber may unbind devices now.
type Unbind struct {
	Off   bool `json:"off,omitempty"` // only the admin unbinds
	Limit int  `json:"limit"`         // unbinds allowed in Days; 0: no limit
	Days  int  `json:"days"`
	Left  int  `json:"left"` // unbinds left now; -1: no limit
	// After is when the next unbind is allowed; absent: now (while Left allows).
	After *time.Time `json:"after,omitempty"`
	// ReturnHours is how long an unbound device may not bind again; 0: at once, -1: until the
	// admin lets it.
	ReturnHours int `json:"return_hours"`
}

// Balance is an amount in minor units of its currency (ISO 4217).
type Balance struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

// Where the subscriber renews (Renew.Via).
const (
	RenewWeb      = "web"      // the panel's web checkout, on the subscription page
	RenewTelegram = "telegram" // the panel's Telegram bot, with this subscription
	RenewSupport  = "support"  // the admin's support link: the panel sells nothing itself
)

// Renew is where the subscriber renews: a link the app opens outside itself.
type Renew struct {
	Via string `json:"via"`
	URL string `json:"url"`
}

// PaymentAccess is what is left of an expired subscription's renewal access.
type PaymentAccess struct {
	Until time.Time `json:"until"`
	Left  int64     `json:"left"` // bytes
}
