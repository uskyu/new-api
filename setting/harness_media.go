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

	// HarnessMediaLedgerSubjectAllowlistOptionKey is required whenever the
	// switch above is on. Values are comma or newline separated and matched
	// exactly (trimmed, case-sensitive). An empty value denies every caller:
	// the global switch alone must never enable fact capture (fail-closed).
	//
	// A configured subject list also excludes non-Harness callers, which carry no
	// verified subject, so they cannot capture media facts by accident.
	HarnessMediaLedgerSubjectAllowlistOptionKey = "HarnessMediaLedgerSubjectAllowlist"

	// HarnessMediaLedgerModelAllowlistOptionKey optionally narrows the switch to
	// origin models. Values follow the same comma/newline separated, trimmed,
	// case-sensitive exact-match rules. An empty value places no model
	// restriction for an allowed subject; a configured value additionally
	// requires the origin model to match.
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
// facts. The global switch must be on and a non-empty subject allowlist must
// contain the caller's verified subject; otherwise the decision is false
// (fail-closed). Once the subject matches, an empty model allowlist leaves
// models unrestricted, while a configured list must also contain the origin
// model. An unverified caller has an empty subject, which can never match a
// parsed list because parsing drops empty entries.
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
	if len(subjects) == 0 {
		// The switch is on but no subject was allowlisted. A global-on flag is
		// not an authorization: without a named subject every caller is denied.
		return false
	}
	if !slices.Contains(subjects, subject) {
		return false
	}
	models := harnessMediaLedgerAllowlist(modelRaw)
	return len(models) == 0 || slices.Contains(models, model)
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
