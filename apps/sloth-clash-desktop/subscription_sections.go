package main

import "encoding/json"

// MikanSections is X-Mikan-Sections (mikan #347): the sections a mikan panel gathers the
// subscription's servers into, in the panel's order. In the profile each section with servers
// of the client's is a select group, and the main group lists those groups in place of the
// sections' servers, so a server inside a section carries traffic only while the main group
// points at the section's group.
type MikanSections struct {
	// Main is the profile's main group, the one listing the sections' groups; "" when the
	// panel named none.
	Main     string         `json:"main,omitempty"`
	Sections []MikanSection `json:"sections"`
}

// MikanSection is one section of MikanSections.
type MikanSection struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Group is the section's group in the profile, byte for byte; "" when the profile has none.
	Group string `json:"group,omitempty"`
	// Proxies are the names of the section's servers in the profile; none when they did not fit
	// in the header.
	Proxies []string `json:"proxies,omitempty"`
}

// mikanSectionsVersion is the version of X-Mikan-Sections Kabosu reads: the panel raises it
// only for a change an app of this version would read wrong.
const mikanSectionsVersion = 1

// parseMikanSections reads X-Mikan-Sections by the rules of X-Mikan-Groups. Nil without the
// header, with another version or with no section left to show: the app then shows the
// profile's groups as it would for an older panel.
func parseMikanSections(raw string) *MikanSections {
	b, ok := mikanHeaderJSON(raw)
	if !ok {
		return nil
	}
	var wire struct {
		V        int    `json:"v"`
		Main     string `json:"main"`
		Sections []struct {
			ID      int64    `json:"id"`
			Name    string   `json:"name"`
			Group   string   `json:"group"`
			Proxies []string `json:"proxies"`
		} `json:"sections"`
	}
	if json.Unmarshal(b, &wire) != nil || wire.V != mikanSectionsVersion {
		return nil
	}
	out := &MikanSections{Main: mikanProfileKey(wire.Main)}
	for i, s := range wire.Sections {
		if i >= maxMikanEntries {
			break
		}
		name := mikanLabel(s.Name)
		if name == "" {
			continue
		}
		section := MikanSection{ID: s.ID, Name: name, Group: mikanProfileKey(s.Group), Proxies: mikanProxyNames(s.Proxies)}
		// The main group is no section's group: picking a server in it must not point it at itself.
		if section.Group == out.Main {
			section.Group = ""
		}
		out.Sections = append(out.Sections, section)
	}
	if len(out.Sections) == 0 {
		return nil
	}
	return out
}
