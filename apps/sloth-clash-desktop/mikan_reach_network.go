package main

import "SlothClashDesktop/mikanapi"

// reachNetwork is where the device is, as a reach report tells the panel: the
// operator (MCC-MNC over a cellular network, else the provider's ASN or name),
// the country and the region. Windows, macOS and Linux name no operator
// without something personal: a desktop has no SIM, so no codes of a mobile
// network the checks run over; the system does not name the provider of a
// Wi-Fi or Ethernet line, and its AS or name would take asking a service
// about the device's public address, which is never done. The panel drops the
// country and the region of a report without an operator, so they do not go
// either (the system's region setting is the user's choice anyway, not where
// the device is). A nil network is left out of the report.
func reachNetwork() *mikanapi.Network {
	return nil
}
