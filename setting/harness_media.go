package setting

import (
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

const (
	// HarnessMediaLedgerOptionKey is the production switch for the P1-A media
	// ledger extension. It is absent by default, which means disabled.
	//
	// The switch is sampled once per relay (and persisted on the task billing
	// context at submission), so turning it on or off affects new requests only.
	// One switch controls fact capture, the B1/B3 diff and the wire fields together;
	// gating only the wire would still change event counts and record versions.
	HarnessMediaLedgerOptionKey = "HarnessMediaLedgerEnabled"

	// HarnessMediaLedgerSubjectAllowlistOptionKey narrows the switch to verified
	// Harness subjects. Values are comma or newline separated and matched exactly
	// (trimmed, case-sensitive). An empty value places no subject restriction,
	// but it never enables the ledger by itself: the switch above must be on.
	//
	// A configured subject list also excludes non-Harness callers, which carry no
	// verified subject, so they cannot capture media facts by accident.
	HarnessMediaLedgerSubjectAllowlistOptionKey = "HarnessMediaLedgerSubjectAllowlist"

	// HarnessMediaLedgerModelAllowlistOptionKey narrows the switch to origin
	// models. Values follow the same comma/newline separated, trimmed,
	// case-sensitive exact-match rules. Every configured list must match: with
	// both lists set, both the subject and the model are required.
	HarnessMediaLedgerModelAllowlistOptionKey = "HarnessMediaLedgerModelAllowlist"
)

// HarnessMediaLedgerEnabled reports the global switch only. Scoped decisions
// must use HarnessMediaLedgerEnabledFor so allowlists are enforced.
func HarnessMediaLedgerEnabled() bool {
	common.OptionMapRWMutex.RLock()
	raw := ""
	if common.OptionMap != nil {
		raw = common.OptionMap[HarnessMediaLedgerOptionKey]
	}
	common.OptionMapRWMutex.RUnlock()
	enabled, err := strconv.ParseBool(strings.TrimSpace(raw))
	return err == nil && enabled
}

// HarnessMediaLedgerEnabledFor decides whether this relay may capture media
// facts. The global switch must be on. An empty allowlist does not restrict
// anything, so with both lists empty every caller keeps the previous global-on
// behavior. A configured list requires an exact match from the corresponding
// identity; an unverified caller has an empty subject and therefore fails a
// configured subject list.
func HarnessMediaLedgerEnabledFor(subject, model string) bool {
	common.OptionMapRWMutex.RLock()
	var enabledRaw, subjectRaw, modelRaw string
	if common.OptionMap != nil {
		enabledRaw = common.OptionMap[HarnessMediaLedgerOptionKey]
		subjectRaw = common.OptionMap[HarnessMediaLedgerSubjectAllowlistOptionKey]
		modelRaw = common.OptionMap[HarnessMediaLedgerModelAllowlistOptionKey]
	}
	common.OptionMapRWMutex.RUnlock()

	enabled, err := strconv.ParseBool(strings.TrimSpace(enabledRaw))
	if err != nil || !enabled {
		return false
	}
	subjects := harnessMediaLedgerAllowlist(subjectRaw)
	models := harnessMediaLedgerAllowlist(modelRaw)
	if len(subjects) == 0 && len(models) == 0 {
		return true
	}
	if len(subjects) > 0 && !slices.Contains(subjects, subject) {
		return false
	}
	if len(models) > 0 && !slices.Contains(models, model) {
		return false
	}
	return true
}

// harnessMediaLedgerAllowlist splits an allowlist option into trimmed, non-empty
// entries. Comma, newline and carriage return all separate values, and consecutive
// separators never produce empty entries.
func harnessMediaLedgerAllowlist(raw string) []string {
	var entries []string
	for field := range strings.FieldsFuncSeq(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r'
	}) {
		if entry := strings.TrimSpace(field); entry != "" {
			entries = append(entries, entry)
		}
	}
	return entries
}
