package controller

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/gin-gonic/gin"
)

// harnessModelCapabilityImportError is one rejected import item. It keeps the
// item's source index so an operator can fix the exact row in a pasted batch.
type harnessModelCapabilityImportError struct {
	Index        int    `json:"index"`
	ModelName    string `json:"model_name"`
	ResourcePool string `json:"resource_pool"`
	Message      string `json:"message"`
}

// harnessModelCapabilityImportResult is shared by POST /import and POST /seed.
// Errors is always an array so a partial success never serialises as null.
type harnessModelCapabilityImportResult struct {
	Created int                                 `json:"created"`
	Updated int                                 `json:"updated"`
	Skipped int                                 `json:"skipped"`
	Errors  []harnessModelCapabilityImportError `json:"errors"`
}

type harnessModelCapabilityImportRequest struct {
	Items     []model.ModelCallCapability `json:"items"`
	Overwrite bool                        `json:"overwrite"`
}

type harnessModelCapabilitySeedRequest struct {
	Overwrite bool `json:"overwrite"`
}

// normalizeHarnessModelCapability validates and canonicalizes one inbound row.
// The catalog's tier ids are the source of truth for resource pools, only media
// pools (video/image) publish capability metadata, and a row's kind must equal
// its pool's kind. Input modes and verification statuses are closed enums
// because the platform groups models by them.
func normalizeHarnessModelCapability(row *model.ModelCallCapability, config setting.HarnessCatalogConfig) error {
	row.ModelName = strings.TrimSpace(row.ModelName)
	row.ResourcePool = strings.TrimSpace(row.ResourcePool)
	row.Kind = strings.ToLower(strings.TrimSpace(row.Kind))

	if row.ModelName == "" {
		return errors.New("model_name is required")
	}
	if row.ResourcePool == "" {
		return errors.New("resource_pool is required")
	}
	tierKind, configured := "", false
	for _, tier := range config.Tiers {
		if tier.ID == row.ResourcePool {
			tierKind = tier.Kind
			configured = true
			break
		}
	}
	if !configured {
		return fmt.Errorf("resource_pool %q is not a configured tier", row.ResourcePool)
	}
	if tierKind != setting.HarnessCatalogKindVideo && tierKind != setting.HarnessCatalogKindImage {
		// Text and audio pools serve models without call-capability metadata; the
		// catalogue advertises no media contract for them, so a row must not exist.
		return fmt.Errorf("resource_pool %q does not publish model capabilities", row.ResourcePool)
	}
	switch row.Kind {
	case model.ModelCallCapabilityKindVideo, model.ModelCallCapabilityKindImage:
	default:
		return errors.New("kind must be video or image")
	}
	if row.Kind != tierKind {
		return fmt.Errorf("kind %q must match resource pool %q kind %q", row.Kind, row.ResourcePool, tierKind)
	}

	row.BillingBasis = strings.ToLower(strings.TrimSpace(row.BillingBasis))
	switch row.BillingBasis {
	case "", model.ModelCallCapabilityBillingSecond, model.ModelCallCapabilityBillingPerRequest,
		model.ModelCallCapabilityBillingPerImage, model.ModelCallCapabilityBillingToken:
	default:
		return errors.New("billing_basis must be billing_second, per_request, per_image or token")
	}
	if row.Kind == model.ModelCallCapabilityKindImage {
		// Image models have no reference-video billing dimension; keeping the
		// field at "none" avoids an omitted form field becoming "unknown" on
		// every image-row edit.
		row.ReferenceVideoBilling = model.ModelCallCapabilityReferenceVideoBillingNone
	} else {
		row.ReferenceVideoBilling = model.NormalizeModelCallCapabilityReferenceVideoBilling(row.ReferenceVideoBilling)
		if !model.IsModelCallCapabilityReferenceVideoBilling(row.ReferenceVideoBilling) {
			return errors.New("reference_video_billing must be none, additive_ceil, separate_reference_price, conditional_io or unknown")
		}
	}
	if row.MaxReferenceAudios < 0 {
		return errors.New("max_reference_audios must not be negative")
	}
	if row.Kind == model.ModelCallCapabilityKindImage {
		// Reference audio and automatic duration are video-only concepts, so an
		// image row cannot advertise either one.
		row.MaxReferenceAudios = 0
		row.SupportsAutoDuration = false
	}
	if row.DurationMin > row.DurationMax {
		return errors.New("duration_min must not exceed duration_max")
	}

	for index := range row.InputModes {
		row.InputModes[index] = strings.ToLower(strings.TrimSpace(row.InputModes[index]))
	}
	if err := model.ValidateModelCallCapabilityInputModes(row.InputModes); err != nil {
		return err
	}
	for index := range row.AspectRatios {
		row.AspectRatios[index] = strings.TrimSpace(row.AspectRatios[index])
	}
	for index := range row.Resolutions {
		row.Resolutions[index] = strings.TrimSpace(row.Resolutions[index])
	}
	// Input modes are the source of truth. The legacy boolean columns stay in
	// the schema, but a client-supplied value must not contradict the modes.
	row.DeriveFrameSupportFromInputModes()

	for index := range row.Verification {
		entry := &row.Verification[index]
		entry.InputMode = strings.ToLower(strings.TrimSpace(entry.InputMode))
		entry.AspectRatio = strings.TrimSpace(entry.AspectRatio)
		entry.Resolution = strings.TrimSpace(entry.Resolution)
		entry.EvidenceRequestID = strings.TrimSpace(entry.EvidenceRequestID)
		entry.Note = strings.TrimSpace(entry.Note)
		entry.Status = strings.ToLower(strings.TrimSpace(entry.Status))
		if entry.Status == "" {
			entry.Status = model.ModelCallCapabilityStatusUnknown
		}
		switch entry.Status {
		case model.ModelCallCapabilityStatusVerified:
			if entry.EvidenceRequestID == "" {
				return errors.New("verified verification requires evidence_request_id")
			}
		case model.ModelCallCapabilityStatusDeclared, model.ModelCallCapabilityStatusUnknown:
		default:
			return fmt.Errorf("verification status %q must be verified, declared or unknown", entry.Status)
		}
		// An empty input mode cannot describe which calling convention the
		// evidence row proved, so it is rejected for every status, including
		// video_edit: the mode itself is one of the nine enum values.
		if entry.InputMode == "" {
			return fmt.Errorf("verification[%d].input_mode is required", index)
		}
		if !model.IsModelCallCapabilityInputMode(entry.InputMode) {
			return fmt.Errorf("verification[%d].input_mode %q is not a valid input mode", index, entry.InputMode)
		}
	}
	pruneStaleHarnessModelCapabilityVerification(row)
	return nil
}

// pruneStaleHarnessModelCapabilityVerification drops any evidence row whose
// input mode, aspect ratio or resolution is no longer declared by the spec. The
// entry is dropped for every status, including verified: evidence only proves a
// combination the row actually advertises, so a removed combination must lose
// its evidence instead of keeping a claim the spec no longer makes. Demoting
// instead of dropping would leave a misleading "declared" row behind.
//
// It runs after input modes and verification entries are normalized, at the one
// validation boundary shared by create, update and import.
func pruneStaleHarnessModelCapabilityVerification(row *model.ModelCallCapability) {
	if len(row.Verification) == 0 {
		return
	}
	kept := row.Verification[:0]
	for _, entry := range row.Verification {
		if !slices.Contains(row.InputModes, entry.InputMode) {
			continue
		}
		if entry.AspectRatio != "" && !slices.Contains(row.AspectRatios, entry.AspectRatio) {
			continue
		}
		if entry.Resolution != "" && !slices.Contains(row.Resolutions, entry.Resolution) {
			continue
		}
		kept = append(kept, entry)
	}
	row.Verification = kept
}

// normalizeHarnessModelCapabilityArrays keeps list responses stable: an empty
// JSON array is easier for the console to iterate than null.
func normalizeHarnessModelCapabilityArrays(row *model.ModelCallCapability) {
	if row.InputModes == nil {
		row.InputModes = model.ModelCallCapabilityStringList{}
	}
	if row.AspectRatios == nil {
		row.AspectRatios = model.ModelCallCapabilityStringList{}
	}
	if row.Resolutions == nil {
		row.Resolutions = model.ModelCallCapabilityStringList{}
	}
	if row.FixedDurations == nil {
		row.FixedDurations = model.ModelCallCapabilityIntList{}
	}
	if row.Verification == nil {
		row.Verification = model.ModelCallCapabilityVerificationList{}
	}
}

// ListHarnessModelCapabilities serves the operator list. Filters are exact for
// resource_pool/kind, contains-based for keyword, and status matches any
// verification entry with that state.
func ListHarnessModelCapabilities(c *gin.Context) {
	page := 1
	if raw := strings.TrimSpace(c.Query("page")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid page"))
			return
		}
		page = parsed
	}
	pageSize := 20
	if raw := strings.TrimSpace(c.Query("page_size")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid page size"))
			return
		}
		pageSize = parsed
		if pageSize > 100 {
			pageSize = 100
		}
	}

	kind := strings.ToLower(strings.TrimSpace(c.Query("kind")))
	if kind != "" {
		switch kind {
		case model.ModelCallCapabilityKindVideo, model.ModelCallCapabilityKindImage:
		default:
			common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Unknown model capability kind"))
			return
		}
	}
	status := strings.ToLower(strings.TrimSpace(c.Query("status")))
	if status != "" {
		switch status {
		case model.ModelCallCapabilityStatusVerified, model.ModelCallCapabilityStatusDeclared, model.ModelCallCapabilityStatusUnknown:
		default:
			common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Unknown verification status"))
			return
		}
	}

	rows, total, err := model.ListModelCallCapabilities(model.ModelCallCapabilityListQuery{
		Page:         page,
		PageSize:     pageSize,
		ResourcePool: c.Query("resource_pool"),
		Kind:         kind,
		Status:       status,
		Keyword:      c.Query("keyword"),
	})
	if err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, err)
		return
	}

	items := make([]model.ModelCallCapability, 0, len(rows))
	for index := range rows {
		normalizeHarnessModelCapabilityArrays(&rows[index])
		items = append(items, rows[index])
	}
	pageInfo := common.PageInfo{Page: page, PageSize: pageSize}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(items)
	common.ApiSuccess(c, pageInfo)
}

// CreateHarnessModelCapability creates one capability row. A duplicate
// (model_name, resource_pool) pair answers 409 instead of a driver error.
func CreateHarnessModelCapability(c *gin.Context) {
	var input model.ModelCallCapability
	if err := c.ShouldBindJSON(&input); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid model capability"))
		return
	}
	if err := normalizeHarnessModelCapability(&input, setting.GetHarnessCatalogConfig()); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage(err.Error()))
		return
	}
	input.ID = 0
	input.UpdatedBy = common.GetContextKeyInt(c, constant.ContextKeyUserId)
	if err := model.CreateModelCallCapability(&input); err != nil {
		writeHarnessModelCapabilityError(c, err)
		return
	}
	normalizeHarnessModelCapabilityArrays(&input)
	common.ApiSuccess(c, input)
}

// UpdateHarnessModelCapability replaces one row. The path id wins over any id
// in the body, and created_at/updated_by are owned by the server.
func UpdateHarnessModelCapability(c *gin.Context) {
	id, ok := parseHarnessModelCapabilityId(c)
	if !ok {
		return
	}
	existing, err := model.GetModelCallCapabilityById(id)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, err)
		return
	}
	if existing == nil {
		writeHarnessModelCapabilityError(c, model.ErrModelCallCapabilityNotFound)
		return
	}

	var input model.ModelCallCapability
	if err := c.ShouldBindJSON(&input); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid model capability"))
		return
	}
	preserveHarnessModelCapabilityHiddenFieldsOnUpdate(&input, *existing)
	if err := normalizeHarnessModelCapability(&input, setting.GetHarnessCatalogConfig()); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage(err.Error()))
		return
	}
	input.ID = id
	input.CreatedAt = existing.CreatedAt
	input.UpdatedBy = common.GetContextKeyInt(c, constant.ContextKeyUserId)
	if err := model.UpdateModelCallCapability(&input); err != nil {
		writeHarnessModelCapabilityError(c, err)
		return
	}
	normalizeHarnessModelCapabilityArrays(&input)
	common.ApiSuccess(c, input)
}

// preserveHarnessModelCapabilityHiddenFieldsOnUpdate carries over the fields a
// console may no longer render. Update replaces the whole row, so without this
// an edit from a form that omits procurement and contract fields would erase
// them. Each field is kept only when the incoming row leaves it empty.
func preserveHarnessModelCapabilityHiddenFieldsOnUpdate(input *model.ModelCallCapability, existing model.ModelCallCapability) {
	if len(input.RequestContract) == 0 && len(existing.RequestContract) > 0 {
		input.RequestContract = existing.RequestContract
	}
	if strings.TrimSpace(input.BillingBasis) == "" && strings.TrimSpace(existing.BillingBasis) != "" {
		input.BillingBasis = existing.BillingBasis
	}
	if strings.TrimSpace(input.BillingNote) == "" && strings.TrimSpace(existing.BillingNote) != "" {
		input.BillingNote = existing.BillingNote
	}
	if strings.TrimSpace(input.InternalVendor) == "" && strings.TrimSpace(input.InternalCost) == "" &&
		strings.TrimSpace(input.InternalNote) == "" && strings.TrimSpace(input.Source) == "" &&
		(strings.TrimSpace(existing.InternalVendor) != "" || strings.TrimSpace(existing.InternalCost) != "" ||
			strings.TrimSpace(existing.InternalNote) != "" || strings.TrimSpace(existing.Source) != "") {
		input.InternalVendor = existing.InternalVendor
		input.InternalCost = existing.InternalCost
		input.InternalNote = existing.InternalNote
		input.Source = existing.Source
	}
	// A nil Verification means the JSON field was omitted rather than sent as
	// an empty list. Carrying the existing evidence over keeps update semantics
	// safe for a console that does not render evidence; an explicit [] still
	// clears it. Pruning runs afterwards, so carried rows are re-validated
	// against the incoming spec.
	if input.Verification == nil && len(existing.Verification) > 0 {
		// Copy the slice so pruning cannot write through into the row that was
		// read from the database.
		input.Verification = append(model.ModelCallCapabilityVerificationList(nil), existing.Verification...)
	}
}

// DeleteHarnessModelCapability removes one row.
func DeleteHarnessModelCapability(c *gin.Context) {
	id, ok := parseHarnessModelCapabilityId(c)
	if !ok {
		return
	}
	if err := model.DeleteModelCallCapability(id); err != nil {
		writeHarnessModelCapabilityError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"id": id})
}

// ImportHarnessModelCapabilities applies a pasted batch atomically at the
// validation boundary: if any item is invalid, the whole request answers 400 and
// no row is written, so an operator never ends up with a half-imported batch.
// An existing (model_name, resource_pool) pair is skipped unless overwrite is
// true.
func ImportHarnessModelCapabilities(c *gin.Context) {
	var request harnessModelCapabilityImportRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid model capability import"))
		return
	}
	config := setting.GetHarnessCatalogConfig()
	validationErrors := make([]harnessModelCapabilityImportError, 0)
	for index := range request.Items {
		row := &request.Items[index]
		if err := normalizeHarnessModelCapability(row, config); err != nil {
			validationErrors = append(validationErrors, harnessModelCapabilityImportError{
				Index:        index,
				ModelName:    row.ModelName,
				ResourcePool: row.ResourcePool,
				Message:      err.Error(),
			})
		}
	}
	if len(validationErrors) > 0 {
		common.ApiErrorStatus(c, http.StatusBadRequest,
			common.NewMessage("Invalid model capability import"), gin.H{"errors": validationErrors})
		return
	}
	result := applyHarnessModelCapabilityItems(c, request.Items, request.Overwrite)
	common.ApiSuccess(c, result)
}

// SeedHarnessModelCapabilities imports the JSON compiled into the binary. It is
// idempotent: rerunning without overwrite skips every already-present pair.
func SeedHarnessModelCapabilities(c *gin.Context) {
	var request harnessModelCapabilitySeedRequest
	if err := c.ShouldBindJSON(&request); err != nil && !errors.Is(err, io.EOF) {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid seed request"))
		return
	}
	rows, err := model.LoadModelCallCapabilitySeed()
	if err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, err)
		return
	}
	result := applyHarnessModelCapabilityItems(c, rows, request.Overwrite)
	common.ApiSuccess(c, result)
}

func applyHarnessModelCapabilityItems(c *gin.Context, items []model.ModelCallCapability, overwrite bool) harnessModelCapabilityImportResult {
	result := harnessModelCapabilityImportResult{Errors: make([]harnessModelCapabilityImportError, 0)}
	updatedBy := common.GetContextKeyInt(c, constant.ContextKeyUserId)
	config := setting.GetHarnessCatalogConfig()
	for index := range items {
		row := &items[index]
		if err := normalizeHarnessModelCapability(row, config); err != nil {
			result.Errors = append(result.Errors, harnessModelCapabilityImportError{
				Index:        index,
				ModelName:    row.ModelName,
				ResourcePool: row.ResourcePool,
				Message:      err.Error(),
			})
			continue
		}
		row.ID = 0
		row.UpdatedBy = updatedBy
		created, skipped, err := model.UpsertModelCallCapability(row, overwrite)
		if err != nil {
			result.Errors = append(result.Errors, harnessModelCapabilityImportError{
				Index:        index,
				ModelName:    row.ModelName,
				ResourcePool: row.ResourcePool,
				Message:      err.Error(),
			})
			continue
		}
		switch {
		case created:
			result.Created++
		case skipped:
			result.Skipped++
		default:
			result.Updated++
		}
	}
	return result
}

func parseHarnessModelCapabilityId(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid model capability id"))
		return 0, false
	}
	return id, true
}

// writeHarnessModelCapabilityError maps the two domain errors to stable HTTP
// statuses and keeps every other failure as a 500.
func writeHarnessModelCapabilityError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrModelCallCapabilityDuplicate):
		common.ApiErrorStatus(c, http.StatusConflict,
			common.NewMessage("Model capability already exists for this model and resource pool"),
			gin.H{"code": "MODEL_CAPABILITY_DUPLICATE"})
	case errors.Is(err, model.ErrModelCallCapabilityNotFound):
		common.ApiErrorStatus(c, http.StatusNotFound,
			common.NewMessage("Model capability not found"),
			gin.H{"code": "MODEL_CAPABILITY_NOT_FOUND"})
	default:
		common.ApiErrorStatus(c, http.StatusInternalServerError, err)
	}
}
