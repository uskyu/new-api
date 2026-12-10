package controller

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	harnessModelCapabilityTestModel   = "capability-test-model"
	harnessModelCapabilityTestModelB  = "capability-test-model-b"
	harnessModelCapabilityTestModelC  = "capability-test-model-c"
	harnessModelCapabilityTestAdminID = 7
)

func harnessModelCapabilityTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set(string(constant.ContextKeyUserId), harnessModelCapabilityTestAdminID)
		c.Next()
	})
	engine.GET("/api/harness/model-capabilities", ListHarnessModelCapabilities)
	engine.POST("/api/harness/model-capabilities", CreateHarnessModelCapability)
	engine.PUT("/api/harness/model-capabilities/:id", UpdateHarnessModelCapability)
	engine.DELETE("/api/harness/model-capabilities/:id", DeleteHarnessModelCapability)
	engine.POST("/api/harness/model-capabilities/import", ImportHarnessModelCapabilities)
	engine.POST("/api/harness/model-capabilities/seed", SeedHarnessModelCapabilities)
	return engine
}

func harnessModelCapabilityTestRequest(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	if body != nil {
		encoded, err := common.Marshal(body)
		require.NoError(t, err)
		payload = encoded
	}
	return harnessModelCapabilityTestRequestRaw(t, method, path, payload)
}

func harnessModelCapabilityTestRequestRaw(t *testing.T, method, path string, payload []byte) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if payload != nil {
		reader = bytes.NewReader(payload)
	}
	request := httptest.NewRequest(method, path, reader)
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	harnessModelCapabilityTestRouter().ServeHTTP(recorder, request)
	return recorder
}

func harnessModelCapabilityTestEnvelope(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &body))
	return body
}

func harnessModelCapabilityTestData(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	body := harnessModelCapabilityTestEnvelope(t, recorder)
	data, ok := body["data"].(map[string]any)
	require.True(t, ok, "data must be an object, got %T", body["data"])
	return data
}

func harnessModelCapabilityPayload(resourcePool, modelName, kind string) model.ModelCallCapability {
	return model.ModelCallCapability{
		ModelName:          modelName,
		ResourcePool:       resourcePool,
		Kind:               kind,
		InputModes:         model.ModelCallCapabilityStringList{model.ModelCallCapabilityInputModeTextToVideo},
		AspectRatios:       model.ModelCallCapabilityStringList{"16:9"},
		Resolutions:        model.ModelCallCapabilityStringList{"720p"},
		DurationMin:        5,
		DurationMax:        10,
		DurationStep:       5,
		FixedDurations:     model.ModelCallCapabilityIntList{5, 10},
		MaxReferenceImages: 1,
		SupportsFirstFrame: true,
		RequestContract: model.ModelCallCapabilityRequestContract{
			"prompt_field": "prompt",
		},
		BillingBasis: model.ModelCallCapabilityBillingSecond,
		BillingNote:  "billed per generated second",
		Verification: model.ModelCallCapabilityVerificationList{{
			InputMode:         model.ModelCallCapabilityInputModeTextToVideo,
			AspectRatio:       "16:9",
			Resolution:        "720p",
			Status:            model.ModelCallCapabilityStatusVerified,
			EvidenceRequestID: "req-evidence-1",
			VerifiedAt:        1000,
		}},
		InternalVendor: "internal-vendor",
		InternalCost:   "0.10",
		InternalNote:   "never publish",
		Source:         "test",
	}
}

func TestHarnessModelCapabilityCRUDAndUniquePair(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, nil)
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
		{ID: "plan", DisplayName: "畅用计划", Kind: setting.HarnessCatalogKindVideo, Billing: setting.HarnessCatalogBillingPerCall},
		{ID: "image", DisplayName: "图片", Kind: setting.HarnessCatalogKindImage},
	})

	created := harnessModelCapabilityTestRequest(t, http.MethodPost,
		"/api/harness/model-capabilities",
		harnessModelCapabilityPayload("video", harnessModelCapabilityTestModel, model.ModelCallCapabilityKindVideo))
	require.Equal(t, http.StatusOK, created.Code)
	body := harnessModelCapabilityTestEnvelope(t, created)
	assert.True(t, body["success"].(bool))
	data := harnessModelCapabilityTestData(t, created)
	require.NotEmpty(t, data["id"])
	firstID := int64(data["id"].(float64))
	assert.EqualValues(t, harnessModelCapabilityTestAdminID, data["updated_by"])
	assert.Equal(t, "video", data["resource_pool"])
	assert.Equal(t, "internal-vendor", data["internal_vendor"],
		"the admin API returns the full row including internal fields")

	// (model_name, resource_pool) is the unique key.
	duplicate := harnessModelCapabilityTestRequest(t, http.MethodPost,
		"/api/harness/model-capabilities",
		harnessModelCapabilityPayload("video", harnessModelCapabilityTestModel, model.ModelCallCapabilityKindVideo))
	require.Equal(t, http.StatusConflict, duplicate.Code)
	duplicateBody := harnessModelCapabilityTestEnvelope(t, duplicate)
	assert.False(t, duplicateBody["success"].(bool))
	assert.Equal(t, "MODEL_CAPABILITY_DUPLICATE", duplicateBody["code"])
	assert.Contains(t, duplicateBody["message"], "already exists")

	// The same model in another pool is a separate capability.
	otherPool := harnessModelCapabilityTestRequest(t, http.MethodPost,
		"/api/harness/model-capabilities",
		harnessModelCapabilityPayload("plan", harnessModelCapabilityTestModel, model.ModelCallCapabilityKindVideo))
	require.Equal(t, http.StatusOK, otherPool.Code)
	otherData := harnessModelCapabilityTestData(t, otherPool)
	otherID := int64(otherData["id"].(float64))
	require.NotEqual(t, firstID, otherID)

	list := harnessModelCapabilityTestRequest(t, http.MethodGet,
		"/api/harness/model-capabilities?page=1&page_size=10", nil)
	require.Equal(t, http.StatusOK, list.Code)
	listData := harnessModelCapabilityTestData(t, list)
	assert.EqualValues(t, 2, listData["total"])
	assert.EqualValues(t, 1, listData["page"])
	assert.EqualValues(t, 10, listData["page_size"])
	items, ok := listData["items"].([]any)
	require.True(t, ok)
	require.Len(t, items, 2)

	filtered := harnessModelCapabilityTestRequest(t, http.MethodGet,
		"/api/harness/model-capabilities?resource_pool=video&kind=video&keyword=capability-test", nil)
	require.Equal(t, http.StatusOK, filtered.Code)
	filteredData := harnessModelCapabilityTestData(t, filtered)
	assert.EqualValues(t, 1, filteredData["total"])
	items, _ = filteredData["items"].([]any)
	require.Len(t, items, 1)
	firstItem := items[0].(map[string]any)
	assert.Equal(t, "video", firstItem["resource_pool"])
	assert.Equal(t, "unknown", firstItem["reference_video_billing"],
		"the list keeps the normalized reference-video billing field")

	statusFiltered := harnessModelCapabilityTestRequest(t, http.MethodGet,
		"/api/harness/model-capabilities?status=verified", nil)
	require.Equal(t, http.StatusOK, statusFiltered.Code)
	statusData := harnessModelCapabilityTestData(t, statusFiltered)
	assert.EqualValues(t, 2, statusData["total"], "both rows carry a verified entry")

	// PUT replaces the row. The path id wins and created_at is preserved.
	update := harnessModelCapabilityPayload("video", harnessModelCapabilityTestModel, model.ModelCallCapabilityKindVideo)
	update.Resolutions = model.ModelCallCapabilityStringList{"1080p"}
	update.ReferenceVideoBilling = model.ModelCallCapabilityReferenceVideoBillingConditionalIO
	updateResponse := harnessModelCapabilityTestRequest(t, http.MethodPut,
		fmt.Sprintf("/api/harness/model-capabilities/%d", firstID), update)
	require.Equal(t, http.StatusOK, updateResponse.Code)
	updated := harnessModelCapabilityTestData(t, updateResponse)
	assert.EqualValues(t, firstID, updated["id"])
	assert.Equal(t, []any{"1080p"}, updated["resolutions"])
	assert.Equal(t, "conditional_io", updated["reference_video_billing"])
	stored, err := model.GetModelCallCapabilityById(firstID)
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.Equal(t, model.ModelCallCapabilityStringList{"1080p"}, stored.Resolutions)
	assert.Equal(t, "conditional_io", stored.ReferenceVideoBilling)

	// Moving the second row onto the first row's pair must conflict.
	collision := harnessModelCapabilityPayload("video", harnessModelCapabilityTestModel, model.ModelCallCapabilityKindVideo)
	collisionResponse := harnessModelCapabilityTestRequest(t, http.MethodPut,
		fmt.Sprintf("/api/harness/model-capabilities/%d", otherID), collision)
	require.Equal(t, http.StatusConflict, collisionResponse.Code)

	deleted := harnessModelCapabilityTestRequest(t, http.MethodDelete,
		fmt.Sprintf("/api/harness/model-capabilities/%d", firstID), nil)
	require.Equal(t, http.StatusOK, deleted.Code)
	assert.True(t, harnessModelCapabilityTestEnvelope(t, deleted)["success"].(bool))

	missing := harnessModelCapabilityTestRequest(t, http.MethodDelete,
		fmt.Sprintf("/api/harness/model-capabilities/%d", firstID), nil)
	require.Equal(t, http.StatusNotFound, missing.Code)
	missingBody := harnessModelCapabilityTestEnvelope(t, missing)
	assert.Equal(t, "MODEL_CAPABILITY_NOT_FOUND", missingBody["code"])
}

func TestHarnessModelCapabilityValidation(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, nil)
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
		{ID: "chat", DisplayName: "通用对话", Kind: setting.HarnessCatalogKindText},
	})

	verifiedWithoutEvidence := harnessModelCapabilityPayload("video", "invalid-evidence", model.ModelCallCapabilityKindVideo)
	verifiedWithoutEvidence.Verification[0].EvidenceRequestID = ""

	invalidStatus := harnessModelCapabilityPayload("video", "invalid-status", model.ModelCallCapabilityKindVideo)
	invalidStatus.Verification[0].Status = "guessed"

	badDuration := harnessModelCapabilityPayload("video", "invalid-duration", model.ModelCallCapabilityKindVideo)
	badDuration.DurationMin = 20
	badDuration.DurationMax = 10

	unknownPool := harnessModelCapabilityPayload("missing-pool", "invalid-pool", model.ModelCallCapabilityKindVideo)
	badKind := harnessModelCapabilityPayload("video", "invalid-kind", "text")
	videoPoolImageKind := harnessModelCapabilityPayload("video", "image-kind-in-video", model.ModelCallCapabilityKindImage)
	chatPool := harnessModelCapabilityPayload("chat", "chat-pool-capability", model.ModelCallCapabilityKindVideo)

	invalidInputMode := harnessModelCapabilityPayload("video", "invalid-input-mode", model.ModelCallCapabilityKindVideo)
	invalidInputMode.InputModes = model.ModelCallCapabilityStringList{"text"}
	duplicateInputMode := harnessModelCapabilityPayload("video", "duplicate-input-mode", model.ModelCallCapabilityKindVideo)
	duplicateInputMode.InputModes = model.ModelCallCapabilityStringList{
		model.ModelCallCapabilityInputModeTextToVideo,
		model.ModelCallCapabilityInputModeTextToVideo,
	}
	emptyVerificationInputMode := harnessModelCapabilityPayload("video", "empty-verification-input-mode", model.ModelCallCapabilityKindVideo)
	emptyVerificationInputMode.Verification[0].InputMode = ""
	invalidVerificationInputMode := harnessModelCapabilityPayload("video", "invalid-verification-input-mode", model.ModelCallCapabilityKindVideo)
	invalidVerificationInputMode.Verification[0].InputMode = "bogus"
	invalidReferenceVideoBilling := harnessModelCapabilityPayload("video", "invalid-reference-video-billing", model.ModelCallCapabilityKindVideo)
	invalidReferenceVideoBilling.ReferenceVideoBilling = "per_reference_second"

	tests := []struct {
		name string
		body any
		want string
	}{
		{name: "verified requires evidence", body: verifiedWithoutEvidence, want: "evidence_request_id"},
		{name: "status enum", body: invalidStatus, want: "verification status"},
		{name: "duration order", body: badDuration, want: "duration_min"},
		{name: "resource pool must be a configured tier", body: unknownPool, want: "configured tier"},
		{name: "kind enum", body: badKind, want: "kind must be video or image"},
		{name: "video pool rejects image kind", body: videoPoolImageKind, want: "must match resource pool"},
		{name: "non-media pool rejects capability rows", body: chatPool, want: "does not publish model capabilities"},
		{name: "input modes enum", body: invalidInputMode, want: "not a valid input mode"},
		{name: "input modes unique", body: duplicateInputMode, want: "listed more than once"},
		{name: "verification input mode required", body: emptyVerificationInputMode, want: "input_mode is required"},
		{name: "verification input mode enum", body: invalidVerificationInputMode, want: "not a valid input mode"},
		{name: "reference video billing enum", body: invalidReferenceVideoBilling, want: "reference_video_billing"},
		{
			name: "request contract must be an object",
			body: nil,
			want: "Invalid model capability",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.body == nil {
				raw := []byte(`{"model_name":"raw-contract","resource_pool":"video","kind":"video","request_contract":[]}`)
				recorder := harnessModelCapabilityTestRequestRaw(t,
					http.MethodPost, "/api/harness/model-capabilities", raw)
				require.Equal(t, http.StatusBadRequest, recorder.Code)
				body := harnessModelCapabilityTestEnvelope(t, recorder)
				assert.False(t, body["success"].(bool))
				assert.Contains(t, body["message"], test.want)
				return
			}
			recorder := harnessModelCapabilityTestRequest(t, http.MethodPost,
				"/api/harness/model-capabilities", test.body)
			require.Equal(t, http.StatusBadRequest, recorder.Code)
			body := harnessModelCapabilityTestEnvelope(t, recorder)
			assert.False(t, body["success"].(bool))
			assert.Contains(t, body["message"], test.want)
		})
	}
}

// TestHarnessModelCapabilityDerivesFrameSupportAndBilling pins the compatibility
// contract: input modes are the source of truth for the legacy frame booleans,
// reference-video billing is a closed enum normalized from empty, and image_edit
// is a valid image input mode.
func TestHarnessModelCapabilityDerivesFrameSupportAndBilling(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, nil)
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
		{ID: "image", DisplayName: "图片", Kind: setting.HarnessCatalogKindImage},
	})

	firstLast := harnessModelCapabilityPayload("video", "first-last-frame-model", model.ModelCallCapabilityKindVideo)
	firstLast.InputModes = model.ModelCallCapabilityStringList{model.ModelCallCapabilityInputModeFirstLastFrame}
	firstLast.SupportsFirstFrame = false
	firstLast.SupportsLastFrame = false
	firstLast.ReferenceVideoBilling = model.ModelCallCapabilityReferenceVideoBillingSeparateReferencePrice
	recorder := harnessModelCapabilityTestRequest(t, http.MethodPost,
		"/api/harness/model-capabilities", firstLast)
	require.Equal(t, http.StatusOK, recorder.Code)
	data := harnessModelCapabilityTestData(t, recorder)
	assert.Equal(t, true, data["supports_first_frame"])
	assert.Equal(t, true, data["supports_last_frame"])
	assert.Equal(t, "separate_reference_price", data["reference_video_billing"])

	stored, err := model.GetModelCallCapabilityByPair("first-last-frame-model", "video")
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.True(t, stored.SupportsFirstFrame, "the derived booleans are persisted")
	assert.True(t, stored.SupportsLastFrame)
	assert.Equal(t, "separate_reference_price", stored.ReferenceVideoBilling)

	// A stale client value cannot override the modes, and an absent billing mode
	// is stored as unknown.
	textOnly := harnessModelCapabilityPayload("video", "text-only-frame-model", model.ModelCallCapabilityKindVideo)
	textOnly.InputModes = model.ModelCallCapabilityStringList{model.ModelCallCapabilityInputModeTextToVideo}
	textOnly.SupportsFirstFrame = true
	textOnly.SupportsLastFrame = true
	textOnly.ReferenceVideoBilling = ""
	recorder = harnessModelCapabilityTestRequest(t, http.MethodPost,
		"/api/harness/model-capabilities", textOnly)
	require.Equal(t, http.StatusOK, recorder.Code)
	data = harnessModelCapabilityTestData(t, recorder)
	assert.Equal(t, false, data["supports_first_frame"])
	assert.Equal(t, false, data["supports_last_frame"])
	assert.Equal(t, "unknown", data["reference_video_billing"])

	stored, err = model.GetModelCallCapabilityByPair("text-only-frame-model", "video")
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.False(t, stored.SupportsFirstFrame)
	assert.False(t, stored.SupportsLastFrame)
	assert.Equal(t, "unknown", stored.ReferenceVideoBilling)

	// image_edit is accepted alongside the other image input modes.
	imageEdit := harnessModelCapabilityPayload("image", "image-edit-model", model.ModelCallCapabilityKindImage)
	imageEdit.InputModes = model.ModelCallCapabilityStringList{
		model.ModelCallCapabilityInputModeTextToImage,
		model.ModelCallCapabilityInputModeImageEdit,
		model.ModelCallCapabilityInputModeReferenceImage,
	}
	recorder = harnessModelCapabilityTestRequest(t, http.MethodPost,
		"/api/harness/model-capabilities", imageEdit)
	require.Equal(t, http.StatusOK, recorder.Code)
	data = harnessModelCapabilityTestData(t, recorder)
	assert.Equal(t, []any{"text_to_image", "image_edit", "reference_image"}, data["input_modes"])
}

// TestHarnessModelCapabilityAudioLimitAndPruning covers the two spec fields and
// the stale-evidence rule: a negative audio limit is rejected, image rows are
// forced to 0/false, and every evidence row whose input mode, aspect ratio or
// resolution is no longer declared is dropped for every status.
func TestHarnessModelCapabilityAudioLimitAndPruning(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, nil)
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
		{ID: "image", DisplayName: "图片", Kind: setting.HarnessCatalogKindImage},
	})

	negativeAudio := harnessModelCapabilityPayload("video", "negative-audio-model", model.ModelCallCapabilityKindVideo)
	negativeAudio.MaxReferenceAudios = -1
	recorder := harnessModelCapabilityTestRequest(t, http.MethodPost,
		"/api/harness/model-capabilities", negativeAudio)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	body := harnessModelCapabilityTestEnvelope(t, recorder)
	assert.Contains(t, body["message"], "max_reference_audios")

	// A video row may advertise either audio limit and either auto-duration value.
	video := harnessModelCapabilityPayload("video", "audio-video-model", model.ModelCallCapabilityKindVideo)
	video.MaxReferenceAudios = 5
	video.SupportsAutoDuration = true
	recorder = harnessModelCapabilityTestRequest(t, http.MethodPost,
		"/api/harness/model-capabilities", video)
	require.Equal(t, http.StatusOK, recorder.Code)
	data := harnessModelCapabilityTestData(t, recorder)
	assert.EqualValues(t, 5, data["max_reference_audios"])
	assert.Equal(t, true, data["supports_auto_duration"])

	// An image row is forced to 0/false even when the client sends other values.
	image := harnessModelCapabilityPayload("image", "audio-image-model", model.ModelCallCapabilityKindImage)
	image.InputModes = model.ModelCallCapabilityStringList{model.ModelCallCapabilityInputModeTextToImage}
	image.MaxReferenceAudios = 4
	image.SupportsAutoDuration = true
	image.Verification[0].InputMode = model.ModelCallCapabilityInputModeTextToImage
	recorder = harnessModelCapabilityTestRequest(t, http.MethodPost,
		"/api/harness/model-capabilities", image)
	require.Equal(t, http.StatusOK, recorder.Code)
	data = harnessModelCapabilityTestData(t, recorder)
	assert.EqualValues(t, 0, data["max_reference_audios"])
	assert.Equal(t, false, data["supports_auto_duration"])

	storedImage, err := model.GetModelCallCapabilityByPair("audio-image-model", "image")
	require.NoError(t, err)
	require.NotNil(t, storedImage)
	assert.Zero(t, storedImage.MaxReferenceAudios)
	assert.False(t, storedImage.SupportsAutoDuration)

	// Stale evidence: one entry per mismatch, plus two valid entries that must
	// survive. The stale verified entry proves the rule is independent of status.
	pruned := harnessModelCapabilityPayload("video", "stale-evidence-model", model.ModelCallCapabilityKindVideo)
	pruned.InputModes = model.ModelCallCapabilityStringList{
		model.ModelCallCapabilityInputModeTextToVideo,
		model.ModelCallCapabilityInputModeFirstFrame,
	}
	pruned.AspectRatios = model.ModelCallCapabilityStringList{"16:9"}
	pruned.Resolutions = model.ModelCallCapabilityStringList{"720p"}
	pruned.Verification = model.ModelCallCapabilityVerificationList{
		{ // kept
			InputMode:         model.ModelCallCapabilityInputModeTextToVideo,
			AspectRatio:       "16:9",
			Resolution:        "720p",
			Status:            model.ModelCallCapabilityStatusVerified,
			EvidenceRequestID: "req-kept",
		},
		{ // dropped: input mode no longer declared
			InputMode: model.ModelCallCapabilityInputModeReferenceImage,
			Status:    model.ModelCallCapabilityStatusDeclared,
		},
		{ // dropped: aspect ratio no longer declared
			InputMode:   model.ModelCallCapabilityInputModeFirstFrame,
			AspectRatio: "9:16",
			Status:      model.ModelCallCapabilityStatusDeclared,
		},
		{ // dropped: resolution no longer declared, even though it is verified
			InputMode:         model.ModelCallCapabilityInputModeFirstFrame,
			Resolution:        "1080p",
			Status:            model.ModelCallCapabilityStatusVerified,
			EvidenceRequestID: "req-stale",
		},
		{ // kept: empty aspect ratio and resolution fit any spec
			InputMode: model.ModelCallCapabilityInputModeFirstFrame,
			Status:    model.ModelCallCapabilityStatusDeclared,
		},
	}
	recorder = harnessModelCapabilityTestRequest(t, http.MethodPost,
		"/api/harness/model-capabilities", pruned)
	require.Equal(t, http.StatusOK, recorder.Code)
	storedPruned, err := model.GetModelCallCapabilityByPair("stale-evidence-model", "video")
	require.NoError(t, err)
	require.NotNil(t, storedPruned)
	require.Len(t, storedPruned.Verification, 2, "only evidence fitting the declared spec survives")
	assert.Equal(t, "req-kept", storedPruned.Verification[0].EvidenceRequestID)
	assert.Equal(t, model.ModelCallCapabilityStatusDeclared, storedPruned.Verification[1].Status)
	assert.Equal(t, model.ModelCallCapabilityInputModeFirstFrame, storedPruned.Verification[1].InputMode)
}

// TestHarnessModelCapabilityUpdatePreservesHiddenFields pins update semantics for
// a console that no longer renders contract, billing or procurement fields: an
// empty incoming value keeps the stored one, and omitted verification is carried
// over before pruning.
func TestHarnessModelCapabilityUpdatePreservesHiddenFields(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, nil)
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
	})

	created := harnessModelCapabilityPayload("video", "preserve-model", model.ModelCallCapabilityKindVideo)
	created.MaxReferenceAudios = 5
	created.SupportsAutoDuration = true
	require.NoError(t, model.CreateModelCallCapability(&created))
	require.Positive(t, created.ID)

	// The hidden fields are all omitted from the update payload.
	update := model.ModelCallCapability{
		ModelName:          "preserve-model",
		ResourcePool:       "video",
		Kind:               model.ModelCallCapabilityKindVideo,
		InputModes:         model.ModelCallCapabilityStringList{model.ModelCallCapabilityInputModeTextToVideo},
		AspectRatios:       model.ModelCallCapabilityStringList{"16:9"},
		Resolutions:        model.ModelCallCapabilityStringList{"720p"},
		DurationMin:        5,
		DurationMax:        10,
		DurationStep:       5,
		MaxReferenceImages: 1,
		MaxReferenceAudios: 5,
	}
	recorder := harnessModelCapabilityTestRequest(t, http.MethodPut,
		fmt.Sprintf("/api/harness/model-capabilities/%d", created.ID), update)
	require.Equal(t, http.StatusOK, recorder.Code)

	stored, err := model.GetModelCallCapabilityById(created.ID)
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.Equal(t, created.RequestContract, stored.RequestContract, "an empty contract keeps the stored contract")
	assert.Equal(t, model.ModelCallCapabilityBillingSecond, stored.BillingBasis, "an empty billing basis keeps the stored one")
	assert.Equal(t, "billed per generated second", stored.BillingNote, "an empty billing note keeps the stored one")
	assert.Equal(t, "internal-vendor", stored.InternalVendor, "internal fields are kept together")
	assert.Equal(t, "0.10", stored.InternalCost)
	assert.Equal(t, "never publish", stored.InternalNote)
	assert.Equal(t, "test", stored.Source)
	require.Len(t, stored.Verification, 1, "omitted verification is carried over and still fits the spec")
	assert.Equal(t, model.ModelCallCapabilityStatusVerified, stored.Verification[0].Status)
	assert.Equal(t, "req-evidence-1", stored.Verification[0].EvidenceRequestID)

	// An explicitly empty verification list and empty internal fields still
	// replace the stored values; preservation only fills omitted fields.
	cleared := map[string]any{
		"model_name":      "preserve-model",
		"resource_pool":   "video",
		"kind":            "video",
		"input_modes":     []string{model.ModelCallCapabilityInputModeTextToVideo},
		"aspect_ratios":   []string{"16:9"},
		"resolutions":     []string{"720p"},
		"duration_min":    5,
		"duration_max":    10,
		"duration_step":   5,
		"verification":    []any{},
		"internal_vendor": "replacement-vendor",
		"internal_cost":   "0.20",
		"internal_note":   "replacement note",
		"source":          "manual",
	}
	recorder = harnessModelCapabilityTestRequest(t, http.MethodPut,
		fmt.Sprintf("/api/harness/model-capabilities/%d", created.ID), cleared)
	require.Equal(t, http.StatusOK, recorder.Code)
	stored, err = model.GetModelCallCapabilityById(created.ID)
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.Empty(t, stored.Verification, "an explicit empty list clears evidence")
	assert.Equal(t, "replacement-vendor", stored.InternalVendor,
		"a partially supplied internal field set replaces the stored values")
	assert.Equal(t, "manual", stored.Source)
	// Contract and billing are still empty in the request, so they stay stored.
	assert.Equal(t, created.RequestContract, stored.RequestContract)
	assert.Equal(t, model.ModelCallCapabilityBillingSecond, stored.BillingBasis)
}

func TestHarnessModelCapabilityImportAndSeed(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, nil)
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
		{ID: "plan", DisplayName: "畅用计划", Kind: setting.HarnessCatalogKindVideo, Billing: setting.HarnessCatalogBillingPerCall},
	})

	existing := harnessModelCapabilityPayload("video", "existing-model", model.ModelCallCapabilityKindVideo)
	existing.Verification[0].Status = model.ModelCallCapabilityStatusDeclared
	existing.Verification[0].EvidenceRequestID = ""
	require.NoError(t, model.CreateModelCallCapability(&existing))

	newItem := harnessModelCapabilityPayload("plan", "new-model", model.ModelCallCapabilityKindVideo)
	newItem.ReferenceVideoBilling = model.ModelCallCapabilityReferenceVideoBillingAdditiveCeil
	invalid := harnessModelCapabilityPayload("video", "bad-model", model.ModelCallCapabilityKindVideo)
	invalid.Verification[0].EvidenceRequestID = ""

	// One invalid item rejects the whole import with 400 before anything is
	// written, so the valid items in the same batch must not appear either.
	invalidBatch := harnessModelCapabilityTestRequest(t, http.MethodPost,
		"/api/harness/model-capabilities/import", map[string]any{
			"items": []model.ModelCallCapability{
				newItem,
				harnessModelCapabilityPayload("video", "existing-model", model.ModelCallCapabilityKindVideo),
				invalid,
			},
			"overwrite": false,
		})
	require.Equal(t, http.StatusBadRequest, invalidBatch.Code)
	body := harnessModelCapabilityTestEnvelope(t, invalidBatch)
	assert.False(t, body["success"].(bool))
	importErrors, ok := body["errors"].([]any)
	require.True(t, ok, "errors must be an array")
	require.Len(t, importErrors, 1)
	errorItem := importErrors[0].(map[string]any)
	assert.EqualValues(t, 2, errorItem["index"])
	assert.Contains(t, errorItem["message"], "evidence_request_id")
	storedNew, err := model.GetModelCallCapabilityByPair("new-model", "plan")
	require.NoError(t, err)
	assert.Nil(t, storedNew, "an invalid batch must not partially import")

	// Invalid input modes are rejected at the same validation boundary.
	badInputMode := harnessModelCapabilityPayload("video", "bad-input-mode", model.ModelCallCapabilityKindVideo)
	badInputMode.InputModes = model.ModelCallCapabilityStringList{"text"}
	badInputModeRecorder := harnessModelCapabilityTestRequest(t, http.MethodPost,
		"/api/harness/model-capabilities/import", map[string]any{
			"items": []model.ModelCallCapability{badInputMode},
		})
	require.Equal(t, http.StatusBadRequest, badInputModeRecorder.Code)
	badInputModeBody := harnessModelCapabilityTestEnvelope(t, badInputModeRecorder)
	assert.False(t, badInputModeBody["success"].(bool))
	badInputModeErrors, ok := badInputModeBody["errors"].([]any)
	require.True(t, ok)
	require.Len(t, badInputModeErrors, 1)
	assert.Contains(t, badInputModeErrors[0].(map[string]any)["message"], "input_mode")
	storedBadMode, err := model.GetModelCallCapabilityByPair("bad-input-mode", "video")
	require.NoError(t, err)
	assert.Nil(t, storedBadMode)

	// A fully valid batch applies normally and still reports skipped duplicates.
	validBatch := harnessModelCapabilityTestRequest(t, http.MethodPost,
		"/api/harness/model-capabilities/import", map[string]any{
			"items": []model.ModelCallCapability{
				newItem,
				harnessModelCapabilityPayload("video", "existing-model", model.ModelCallCapabilityKindVideo),
			},
			"overwrite": false,
		})
	require.Equal(t, http.StatusOK, validBatch.Code)
	validBody := harnessModelCapabilityTestEnvelope(t, validBatch)
	assert.True(t, validBody["success"].(bool))
	data := validBody["data"].(map[string]any)
	assert.EqualValues(t, 1, data["created"])
	assert.EqualValues(t, 1, data["skipped"])
	assert.EqualValues(t, 0, data["updated"])
	validErrors, ok := data["errors"].([]any)
	require.True(t, ok, "errors must be an array")
	assert.Empty(t, validErrors)

	importedNew, err := model.GetModelCallCapabilityByPair("new-model", "plan")
	require.NoError(t, err)
	require.NotNil(t, importedNew)
	assert.Equal(t, "additive_ceil", importedNew.ReferenceVideoBilling,
		"import must preserve the reference-video billing mode")

	overwriteItem := harnessModelCapabilityPayload("video", "existing-model", model.ModelCallCapabilityKindVideo)
	overwriteItem.Resolutions = model.ModelCallCapabilityStringList{"1080p"}
	overwriteItem.Verification[0].Status = model.ModelCallCapabilityStatusDeclared
	overwriteItem.Verification[0].EvidenceRequestID = ""
	overwriteRecorder := harnessModelCapabilityTestRequest(t, http.MethodPost,
		"/api/harness/model-capabilities/import", map[string]any{
			"items":     []model.ModelCallCapability{overwriteItem},
			"overwrite": true,
		})
	require.Equal(t, http.StatusOK, overwriteRecorder.Code)
	overwriteData := harnessModelCapabilityTestEnvelope(t, overwriteRecorder)["data"].(map[string]any)
	assert.EqualValues(t, 0, overwriteData["created"])
	assert.EqualValues(t, 1, overwriteData["updated"])
	stored, err := model.GetModelCallCapabilityByPair("existing-model", "video")
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.Equal(t, model.ModelCallCapabilityStringList{"1080p"}, stored.Resolutions)

	// The seed endpoint is idempotent and always answers the same counters.
	seedRecorder := harnessModelCapabilityTestRequest(t, http.MethodPost,
		"/api/harness/model-capabilities/seed", map[string]any{"overwrite": false})
	require.Equal(t, http.StatusOK, seedRecorder.Code)
	seedBody := harnessModelCapabilityTestEnvelope(t, seedRecorder)
	assert.True(t, seedBody["success"].(bool))
	seedData := seedBody["data"].(map[string]any)
	_, ok = seedData["errors"].([]any)
	assert.True(t, ok, "seed must report errors as an array")
	for _, key := range []string{"created", "updated", "skipped"} {
		_, exists := seedData[key]
		assert.True(t, exists, "seed result must include %s", key)
	}
}

// TestHarnessModelCapabilityListRejectsBadPagination pins explicit 400s rather
// than silently serving page 1 for a malformed page argument.
func TestHarnessModelCapabilityListRejectsBadPagination(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, nil)
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
	})

	for _, query := range []string{"page=0", "page=abc", "page_size=0", "page_size=abc", "kind=audio", "status=guessed"} {
		recorder := harnessModelCapabilityTestRequest(t, http.MethodGet,
			"/api/harness/model-capabilities?"+query, nil)
		require.Equal(t, http.StatusBadRequest, recorder.Code, query)
		body := harnessModelCapabilityTestEnvelope(t, recorder)
		assert.False(t, body["success"].(bool))
	}

	// A too-large page size is clamped to the project ceiling.
	recorder := harnessModelCapabilityTestRequest(t, http.MethodGet,
		"/api/harness/model-capabilities?page_size=500", nil)
	require.Equal(t, http.StatusOK, recorder.Code)
	data := harnessModelCapabilityTestData(t, recorder)
	assert.EqualValues(t, 100, data["page_size"])
}

// The response shape is fixed by the console contract.
func TestHarnessModelCapabilityListEnvelopeShape(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, nil)
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
	})
	recorder := harnessModelCapabilityTestRequest(t, http.MethodGet,
		"/api/harness/model-capabilities", nil)
	require.Equal(t, http.StatusOK, recorder.Code)
	body := harnessModelCapabilityTestEnvelope(t, recorder)
	assert.True(t, body["success"].(bool))
	data := body["data"].(map[string]any)
	items, ok := data["items"].([]any)
	require.True(t, ok, "items must be an array, got %T", data["items"])
	assert.Empty(t, items)
	for _, key := range []string{"total", "page", "page_size"} {
		_, exists := data[key]
		assert.True(t, exists, "data must include %s", key)
	}
}
