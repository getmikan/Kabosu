package mikanapi

import "time"

// MaxWait is the longest the panel holds a changes request for a change.
const MaxWait = 20 * time.Second

// ChangesQuery is one question of GET changes.
type ChangesQuery struct {
	// Since is the version the app holds: the X-Mikan-Conn of its last subscription fetch, or the
	// Version of the last unchanged answer, sent as it came, byte for byte. "" counts as no
	// version: the answer is changed.
	Since string
	// Wait is how long the panel may hold the request for a change, 0..MaxWait (whole seconds).
	// Through a mikan-sub edge the panel answers at once, with Next 30, whatever it says.
	Wait time.Duration
	// Format is the ?format= of the app's subscription link, if it has one: the panel builds the
	// profile it compares the same way.
	Format string
}

// Changes is the panel's answer to GET changes.
type Changes struct {
	// Changed: the servers of the app's profile are not the ones of Since: fetch the
	// subscription again and apply it.
	Changed bool `json:"changed"`
	// Version is the version now, the next Since: an opaque string, kept whole.
	Version string `json:"version"`
	// Next is how many seconds to wait before asking again; 0: at once.
	Next int `json:"next"`
}
