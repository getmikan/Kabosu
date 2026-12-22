package sharelink

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// fragmentOptsFromFinalMask maps the first TCP "fragment" mask of the Xray
// finalmask parameter fm of a vless:// link,
// {"tcp":[{"type":"fragment","settings":{"packets":"tlshello","length":"10-20","delay":"0"}}]},
// to the proxy's fragment-opts. Other masks are ignored.
//
// The keys and values are those Sloth Clash maps: packets, length, delay and
// max-split as strings, numbers truncated, the lists lengths/delays give
// their first entry, no settings means tlshello. The check is Citrus's own
// (adapter/outbound/fragment.go): only the tlshello kind, a length from 1,
// ranges within 0..MaxInt32. Citrus refuses to load a config with a bad
// fragment-opts, so a mask that fails the check is dropped and the link
// still imports.
func fragmentOptsFromFinalMask(fm string) map[string]any {
	if fm == "" {
		return nil
	}
	var finalMask struct {
		TCP []struct {
			Type     string                     `json:"type"`
			Settings map[string]json.RawMessage `json:"settings"`
		} `json:"tcp"`
	}
	if err := json.Unmarshal([]byte(fm), &finalMask); err != nil {
		return nil
	}
	for _, mask := range finalMask.TCP {
		if !strings.EqualFold(mask.Type, "fragment") {
			continue
		}
		opts := map[string]any{}
		for key, name := range map[string]string{"packets": "packets", "length": "length", "delay": "delay", "maxSplit": "max-split"} {
			raw, ok := mask.Settings[key]
			if !ok {
				continue
			}
			if v, ok := finalMaskValue(raw); ok {
				opts[name] = v
			}
		}
		// Per-piece lists are not supported: take their first entry.
		for key, name := range map[string]string{"lengths": "length", "delays": "delay"} {
			var list []json.RawMessage
			if _, ok := opts[name]; ok || json.Unmarshal(mask.Settings[key], &list) != nil || len(list) == 0 {
				continue
			}
			if v, ok := finalMaskValue(list[0]); ok {
				opts[name] = v
			}
		}
		if len(opts) == 0 {
			opts["packets"] = "tlshello"
		}
		packets, _ := opts["packets"].(string)
		length, _ := opts["length"].(string)
		delay, _ := opts["delay"].(string)
		maxSplit, _ := opts["max-split"].(string)
		if checkFragmentOpts(packets, length, delay, maxSplit) != nil {
			return nil
		}
		return opts
	}
	return nil
}

// finalMaskValue reads a JSON string or number as the string fragment-opts
// fields take; numbers are truncated to an integer.
func finalMaskValue(raw json.RawMessage) (string, bool) {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", false
	}
	switch v := value.(type) {
	case string:
		return v, true
	case float64:
		return strconv.FormatInt(int64(v), 10), true
	}
	return "", false
}

// checkFragmentOpts is FragmentOption.parse of Citrus: packets is empty or
// "tlshello", length a range from 1 (default 10-20), delay and max-split
// ranges from 0. A range is "N" or "N-M" (reversed bounds are swapped) within
// 0..MaxInt32.
func checkFragmentOpts(packets, length, delay, maxSplit string) error {
	if p := strings.TrimSpace(packets); p != "" && !strings.EqualFold(p, "tlshello") {
		return fmt.Errorf(`fragment-opts.packets: only "tlshello" is supported, not %q`, packets)
	}
	lo, err := checkFragmentRange("length", length, "10-20")
	if err != nil {
		return err
	}
	if lo == 0 {
		return errors.New("fragment-opts.length: a record holds at least 1 byte")
	}
	if _, err := checkFragmentRange("delay", delay, "0"); err != nil {
		return err
	}
	_, err = checkFragmentRange("max-split", maxSplit, "0")
	return err
}

// checkFragmentRange is parseFragmentRange of Citrus; it returns the lower bound.
func checkFragmentRange(key, value, fallback string) (int, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		text = fallback
	}
	lo, hi, isRange := strings.Cut(text, "-")
	if !isRange {
		hi = lo
	}
	from, errFrom := strconv.Atoi(strings.TrimSpace(lo))
	to, errTo := strconv.Atoi(strings.TrimSpace(hi))
	if errFrom != nil || errTo != nil || from < 0 || to < 0 || from > math.MaxInt32 || to > math.MaxInt32 {
		return 0, fmt.Errorf("fragment-opts.%s: %q is not a number or a range like 10-20", key, text)
	}
	return min(from, to), nil
}
