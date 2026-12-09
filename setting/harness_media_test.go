package setting

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
)

func setHarnessMediaLedgerOptions(t *testing.T, options map[string]string) {
	t.Helper()
	common.OptionMapRWMutex.Lock()
	previous := common.OptionMap
	common.OptionMap = options
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		common.OptionMap = previous
		common.OptionMapRWMutex.Unlock()
	})
}

// TestHarnessMediaLedgerSeedanceLogicalIDExactMatch pins the allowlist semantics
// the production configuration depends on: the 480P logical entry is enabled only
// when listed verbatim, and similarly named or unlisted models stay closed.
func TestHarnessMediaLedgerSeedanceLogicalIDExactMatch(t *testing.T) {
	const productionModels = "Nano Banana 2.1 1K,seedance2-480p-second-1,seedance2.5-flash-480p-once-2"
	const withLogicalID = productionModels + ",seedance2-480p-second"

	tests := []struct {
		name   string
		models string
		model  string
		want   bool
	}{
		{
			name:   "logical id absent from current production allowlist stays closed",
			models: productionModels, model: "seedance2-480p-second", want: false,
		},
		{
			name:   "listed upstream id stays enabled",
			models: productionModels, model: "seedance2-480p-second-1", want: true,
		},
		{
			name:   "logical id enabled once listed verbatim",
			models: withLogicalID, model: "seedance2-480p-second", want: true,
		},
		{
			name:   "logical id match is case sensitive",
			models: withLogicalID, model: "Seedance2-480p-second", want: false,
		},
		{
			name:   "logical id match is not a prefix",
			models: withLogicalID, model: "seedance2-480p-second-noref", want: false,
		},
		{
			name:   "logical id entry does not enable the upstream id",
			models: "seedance2-480p-second", model: "seedance2-480p-second-1", want: false,
		},
		{
			name:   "unlisted model stays closed",
			models: withLogicalID, model: "seedance2.5-flash-1080p-once-1", want: false,
		},
		{
			name:   "empty model stays closed",
			models: withLogicalID, model: "", want: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setHarnessMediaLedgerOptions(t, map[string]string{
				HarnessMediaLedgerOptionKey:                 "true",
				HarnessMediaLedgerSubjectAllowlistOptionKey: "harness-gateway",
				HarnessMediaLedgerModelAllowlistOptionKey:   test.models,
			})
			assert.Equal(t, test.want, HarnessMediaLedgerEnabledFor("harness-gateway", test.model))
		})
	}
}

func TestHarnessMediaLedgerEnabledForAllowlists(t *testing.T) {
	tests := []struct {
		name          string
		globalEnabled string
		subjects      string
		models        string
		subject       string
		model         string
		want          bool
	}{
		{
			name:    "global option absent",
			subject: "harness-gateway", model: "video-model",
			want: false,
		},
		{
			name:          "global switch off",
			globalEnabled: "false", subject: "harness-gateway", model: "video-model",
			want: false,
		},
		{
			name:          "global switch on with both allowlists empty fails closed",
			globalEnabled: "true", subject: "harness-gateway", model: "video-model",
			want: false,
		},
		{
			name:          "global switch on with separator-only allowlists fails closed",
			globalEnabled: "true", subjects: " , \n ", models: "\n",
			subject: "harness-gateway", model: "video-model",
			want: false,
		},
		{
			name:          "model allowlist without a subject allowlist fails closed",
			globalEnabled: "true", models: "video-model\nimage-model",
			subject: "any-subject", model: "image-model",
			want: false,
		},
		{
			name:          "model allowlist cannot replace a missing subject allowlist",
			globalEnabled: "true", models: "video-model",
			subject: "", model: "video-model",
			want: false,
		},
		{
			name:          "global switch value is trimmed",
			globalEnabled: " true ", subjects: "harness-gateway",
			subject: "harness-gateway", model: "video-model",
			want: true,
		},
		{
			name:          "matching subject with an empty model allowlist allows any model",
			globalEnabled: "true", subjects: "harness-gateway",
			subject: "harness-gateway", model: "video-model",
			want: true,
		},
		{
			name:          "matching subject with an empty model allowlist allows another model",
			globalEnabled: "true", subjects: "harness-gateway",
			subject: "harness-gateway", model: "image-model",
			want: true,
		},
		{
			name:          "subject allowlist trims comma and newline entries",
			globalEnabled: "true", subjects: " harness-gateway ,\n\tharness-secondary \n",
			subject: "harness-gateway", model: "video-model",
			want: true,
		},
		{
			name:          "subject allowlist is exact and case sensitive",
			globalEnabled: "true", subjects: "Harness-Gateway",
			subject: "harness-gateway", model: "video-model",
			want: false,
		},
		{
			name:          "subject allowlist rejects a different subject",
			globalEnabled: "true", subjects: "harness-gateway",
			subject: "harness-secondary", model: "video-model",
			want: false,
		},
		{
			name:          "subject allowlist rejects an empty subject",
			globalEnabled: "true", subjects: "harness-gateway",
			subject: "", model: "video-model",
			want: false,
		},
		{
			name:          "model allowlist matches within an allowed subject",
			globalEnabled: "true", subjects: "harness-gateway", models: "video-model\nimage-model",
			subject: "harness-gateway", model: "image-model",
			want: true,
		},
		{
			name:          "model allowlist rejects a different model",
			globalEnabled: "true", subjects: "harness-gateway", models: "video-model",
			subject: "harness-gateway", model: "image-model",
			want: false,
		},
		{
			name:          "model allowlist rejects an empty model",
			globalEnabled: "true", subjects: "harness-gateway", models: "video-model",
			subject: "harness-gateway", model: "",
			want: false,
		},
		{
			name:          "both allowlists match",
			globalEnabled: "true", subjects: "harness-gateway", models: "video-model",
			subject: "harness-gateway", model: "video-model",
			want: true,
		},
		{
			name:          "both allowlists require the subject",
			globalEnabled: "true", subjects: "harness-gateway", models: "video-model",
			subject: "harness-secondary", model: "video-model",
			want: false,
		},
		{
			name:          "both allowlists require the model",
			globalEnabled: "true", subjects: "harness-gateway", models: "video-model",
			subject: "harness-gateway", model: "image-model",
			want: false,
		},
		{
			name:          "matching allowlists cannot enable the global switch",
			globalEnabled: "false", subjects: "harness-gateway", models: "video-model",
			subject: "harness-gateway", model: "video-model",
			want: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			options := map[string]string{}
			if test.globalEnabled != "" {
				options[HarnessMediaLedgerOptionKey] = test.globalEnabled
			}
			if test.subjects != "" {
				options[HarnessMediaLedgerSubjectAllowlistOptionKey] = test.subjects
			}
			if test.models != "" {
				options[HarnessMediaLedgerModelAllowlistOptionKey] = test.models
			}
			setHarnessMediaLedgerOptions(t, options)

			assert.Equal(t, test.want, HarnessMediaLedgerEnabledFor(test.subject, test.model))
		})
	}
}
