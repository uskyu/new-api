package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupDistributorTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	previousSQLitePath := common.SQLitePath
	previousMaster := common.IsMasterNode
	previousCache := common.MemoryCacheEnabled
	previousSQLite, previousMySQL, previousPostgres := common.UsingSQLite, common.UsingMySQL, common.UsingPostgreSQL

	common.SQLitePath = t.TempDir() + "/distributor.db"
	common.IsMasterNode = false
	common.MemoryCacheEnabled = false
	t.Setenv("SQL_DSN", "")
	t.Setenv("LOG_SQL_DSN", "")
	require.NoError(t, model.InitDB())
	db := model.DB
	require.NotNil(t, db)
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}))
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
		model.DB = previousDB
		common.SQLitePath = previousSQLitePath
		common.IsMasterNode = previousMaster
		common.MemoryCacheEnabled = previousCache
		common.UsingSQLite = previousSQLite
		common.UsingMySQL = previousMySQL
		common.UsingPostgreSQL = previousPostgres
	})
	return db
}

func TestDistributeModelAvailability(t *testing.T) {
	require.NoError(t, i18n.Init())
	autoGroups := setting.AutoGroups2JsonString()
	usableGroups := setting.UserUsableGroups2JSONString()
	t.Cleanup(func() {
		require.NoError(t, setting.UpdateAutoGroupsByJsonString(autoGroups))
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(usableGroups))
	})
	require.NoError(t, setting.UpdateAutoGroupsByJsonString(`["default","vip"]`))
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default","vip":"VIP"}`))

	db := setupDistributorTestDB(t)
	for _, channel := range []*model.Channel{
		{Group: "default", Models: "online", Status: common.ChannelStatusEnabled},
		{Group: "default", Models: "auto-paused", Status: common.ChannelStatusAutoDisabled},
		{Group: "vip", Models: "vip-disabled", Status: common.ChannelStatusManuallyDisabled},
		{Group: "vip", Models: "vip-enabled", Status: common.ChannelStatusEnabled},
		{Group: "private", Models: "private-only", Status: common.ChannelStatusEnabled},
	} {
		channel.Type = constant.ChannelTypeOpenAI
		channel.Key = "routing-test"
		require.NoError(t, db.Create(channel).Error)
		require.NoError(t, channel.AddAbilities(db))
	}

	for _, testCase := range []struct {
		name   string
		group  string
		model  string
		status int
	}{
		{name: "model in no group", group: "default", model: "missing", status: http.StatusNotFound},
		{name: "model only in another group", group: "default", model: "private-only", status: http.StatusNotFound},
		{name: "auto disabled channel", group: "default", model: "auto-paused", status: http.StatusServiceUnavailable},
		{name: "manually disabled channel", group: "vip", model: "vip-disabled", status: http.StatusServiceUnavailable},
		{name: "enabled channel", group: "auto", model: "online", status: http.StatusNoContent},
		{name: "enabled channel in later auto group", group: "auto", model: "vip-enabled", status: http.StatusNoContent},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			router := gin.New()
			router.POST("/v1/chat/completions", func(c *gin.Context) {
				common.SetContextKey(c, constant.ContextKeyUsingGroup, testCase.group)
				common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
			}, Distribute(), func(c *gin.Context) {
				c.Status(http.StatusNoContent)
			})

			request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"`+testCase.model+`"}`))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Accept-Language", "en")
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			require.Equal(t, testCase.status, recorder.Code, recorder.Body.String())
			if testCase.status == http.StatusNotFound {
				assert.Contains(t, recorder.Body.String(), `"code":"model_not_found"`)
				assert.Contains(t, recorder.Body.String(), "Model "+testCase.model+" is not configured for any group available to this request")
			}
			if testCase.status == http.StatusServiceUnavailable {
				assert.Contains(t, recorder.Body.String(), "No available channel for model "+testCase.model)
			}
		})
	}
}

func TestDistributeRequestBodyFailuresReportCause(t *testing.T) {
	require.NoError(t, i18n.Init())
	previousLimit := constant.MaxRequestBodyMB
	constant.MaxRequestBodyMB = 1
	t.Cleanup(func() { constant.MaxRequestBodyMB = previousLimit })

	router := gin.New()
	router.POST("/v1/chat/completions", Distribute(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	for _, testCase := range []struct {
		name    string
		body    io.Reader
		status  int
		message string
	}{
		{
			name:    "body over the limit",
			body:    strings.NewReader(`{"model":"gpt-x","input":"` + strings.Repeat("a", 1<<20) + `"}`),
			status:  http.StatusRequestEntityTooLarge,
			message: "Invalid request: request body exceeds 1 MB: request body too large",
		},
		{
			name:    "body cut off",
			body:    io.MultiReader(strings.NewReader(`{"model":"gpt-x","input":"`), iotest.ErrReader(io.ErrUnexpectedEOF)),
			status:  http.StatusBadRequest,
			message: "Invalid request: unexpected EOF",
		},
		{
			name:    "invalid JSON",
			body:    strings.NewReader(`{"model":"gpt-x",`),
			status:  http.StatusBadRequest,
			message: "Invalid request: unexpected end of JSON input",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", testCase.body)
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Accept-Language", "en")
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			require.Equal(t, testCase.status, recorder.Code, recorder.Body.String())
			assert.Contains(t, recorder.Body.String(), testCase.message)
			assert.NotContains(t, recorder.Body.String(), "Invalid request: Invalid request:")
		})
	}
}
