package router

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"

	// Import oauth package to register providers via init()
	_ "github.com/QuantumNous/new-api/oauth"

	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
)

func SetApiRouter(router *gin.Engine) {
	apiRouter := router.Group("/api")
	apiRouter.Use(middleware.RouteTag("api"))
	apiRouter.Use(gzip.Gzip(gzip.DefaultCompression))
	apiRouter.Use(middleware.BodyStorageCleanup()) // 清理请求体存储
	apiRouter.Use(middleware.GlobalAPIRateLimit())
	{
		apiRouter.GET("/setup", controller.GetSetup)
		apiRouter.POST("/setup", controller.PostSetup)
		apiRouter.GET("/status", controller.GetStatus)
		apiRouter.GET("/chat_widget", controller.GetChatWidget)
		apiRouter.GET("/uptime/status", controller.GetUptimeKumaStatus)
		apiRouter.GET("/models", middleware.UserAuth(), controller.DashboardListModels)
		apiRouter.GET("/status/test", middleware.AdminAuth(), controller.TestStatus)
		apiRouter.GET("/notice", controller.GetNotice)
		apiRouter.GET("/user-agreement", controller.GetUserAgreement)
		apiRouter.GET("/privacy-policy", controller.GetPrivacyPolicy)
		apiRouter.GET("/about", controller.GetAbout)
		//apiRouter.GET("/midjourney", controller.GetMidjourney)
		apiRouter.GET("/home_page_content", controller.GetHomePageContent)
		apiRouter.GET("/pricing", middleware.TryUserAuth(), controller.GetPricing)
		apiRouter.GET("/verification", middleware.EmailVerificationRateLimit(), middleware.TurnstileCheck(), controller.SendEmailVerification)
		apiRouter.GET("/reset_password", middleware.CriticalRateLimit(), middleware.TurnstileCheck(), controller.SendPasswordResetEmail)
		apiRouter.POST("/user/reset", middleware.CriticalRateLimit(), controller.ResetPassword)
		quickLoginRoute := apiRouter.Group("/quick-login")
		{
			quickLoginRoute.POST("/start", middleware.CriticalRateLimit(), middleware.DisableCache(), controller.StartQuickLogin)
			quickLoginRoute.POST("/exchange", middleware.CriticalRateLimit(), middleware.DisableCache(), controller.ExchangeQuickLogin)
			quickLoginRoute.GET("/authorize", middleware.UserAuth(), middleware.DisableCache(), controller.GetQuickLoginAuthorization)
			quickLoginRoute.POST("/approve", middleware.UserAuth(), middleware.CriticalRateLimit(), middleware.DisableCache(), controller.ApproveQuickLogin)
		}
		// OAuth routes - specific routes must come before :provider wildcard
		apiRouter.GET("/oauth/state", middleware.CriticalRateLimit(), controller.GenerateOAuthCode)
		apiRouter.POST("/oauth/email/bind", middleware.CriticalRateLimit(), controller.EmailBind)
		// Non-standard OAuth (WeChat, Telegram) - keep original routes
		apiRouter.GET("/oauth/wechat", middleware.CriticalRateLimit(), controller.WeChatAuth)
		apiRouter.POST("/oauth/wechat/bind", middleware.CriticalRateLimit(), controller.WeChatBind)
		apiRouter.GET("/oauth/telegram/login", middleware.CriticalRateLimit(), controller.TelegramLogin)
		apiRouter.GET("/oauth/telegram/bind", middleware.CriticalRateLimit(), controller.TelegramBind)
		// Standard OAuth providers (GitHub, Discord, OIDC, LinuxDO) - unified route
		apiRouter.GET("/oauth/:provider", middleware.CriticalRateLimit(), controller.HandleOAuth)
		apiRouter.GET("/ratio_config", middleware.CriticalRateLimit(), controller.GetRatioConfig)

		apiRouter.POST("/stripe/webhook", controller.StripeWebhook)
		apiRouter.POST("/creem/webhook", controller.CreemWebhook)
		apiRouter.POST("/waffo/webhook", controller.WaffoWebhook)

		// Universal secure verification routes
		apiRouter.POST("/verify", middleware.UserAuth(), middleware.CriticalRateLimit(), controller.UniversalVerify)

		userRoute := apiRouter.Group("/user")
		{
			userRoute.POST("/register", middleware.CriticalRateLimit(), middleware.TurnstileCheck(), controller.Register)
			userRoute.POST("/login", middleware.CriticalRateLimit(), middleware.TurnstileCheck(), controller.Login)
			userRoute.POST("/login/2fa", middleware.CriticalRateLimit(), controller.Verify2FALogin)
			userRoute.POST("/passkey/login/begin", middleware.CriticalRateLimit(), controller.PasskeyLoginBegin)
			userRoute.POST("/passkey/login/finish", middleware.CriticalRateLimit(), controller.PasskeyLoginFinish)
			//userRoute.POST("/tokenlog", middleware.CriticalRateLimit(), controller.TokenLog)
			userRoute.GET("/logout", controller.Logout)
			userRoute.POST("/epay/notify", controller.EpayNotify)
			userRoute.GET("/epay/notify", controller.EpayNotify)
			userRoute.GET("/groups", controller.GetUserGroups)

			selfRoute := userRoute.Group("/")
			selfRoute.Use(middleware.UserAuth())
			{
				selfRoute.GET("/self/groups", controller.GetUserGroups)
				selfRoute.GET("/self", controller.GetSelf)
				selfRoute.GET("/models", controller.GetUserModels)
				selfRoute.PUT("/self", controller.UpdateSelf)
				selfRoute.DELETE("/self", controller.DeleteSelf)
				selfRoute.GET("/token", controller.GenerateAccessToken)
				selfRoute.GET("/passkey", controller.PasskeyStatus)
				selfRoute.POST("/passkey/register/begin", controller.PasskeyRegisterBegin)
				selfRoute.POST("/passkey/register/finish", controller.PasskeyRegisterFinish)
				selfRoute.POST("/passkey/verify/begin", controller.PasskeyVerifyBegin)
				selfRoute.POST("/passkey/verify/finish", controller.PasskeyVerifyFinish)
				selfRoute.DELETE("/passkey", controller.PasskeyDelete)
				selfRoute.GET("/aff", controller.GetAffCode)
				selfRoute.GET("/topup/info", controller.GetTopUpInfo)
				selfRoute.GET("/topup/self", controller.GetUserTopUps)
				selfRoute.GET("/redemption/self", controller.GetUserRedemptionBills)
				selfRoute.POST("/topup", middleware.CriticalRateLimit(), controller.TopUp)
				selfRoute.POST("/pay", middleware.CriticalRateLimit(), controller.RequestEpay)
				selfRoute.POST("/amount", controller.RequestAmount)
				selfRoute.POST("/stripe/pay", middleware.CriticalRateLimit(), controller.RequestStripePay)
				selfRoute.POST("/stripe/amount", controller.RequestStripeAmount)
				selfRoute.POST("/creem/pay", middleware.CriticalRateLimit(), controller.RequestCreemPay)
				selfRoute.POST("/waffo/pay", middleware.CriticalRateLimit(), controller.RequestWaffoPay)
				selfRoute.POST("/aff_transfer", controller.TransferAffQuota)
				selfRoute.PUT("/setting", controller.UpdateUserSetting)

				// 2FA routes
				selfRoute.GET("/2fa/status", controller.Get2FAStatus)
				selfRoute.POST("/2fa/setup", controller.Setup2FA)
				selfRoute.POST("/2fa/enable", controller.Enable2FA)
				selfRoute.POST("/2fa/disable", controller.Disable2FA)
				selfRoute.POST("/2fa/backup_codes", controller.RegenerateBackupCodes)

				// Check-in routes
				selfRoute.GET("/checkin", controller.GetCheckinStatus)
				selfRoute.POST("/checkin", middleware.TurnstileCheck(), controller.DoCheckin)

				// Custom OAuth bindings
				selfRoute.GET("/oauth/bindings", controller.GetUserOAuthBindings)
				selfRoute.DELETE("/oauth/bindings/:provider_id", controller.UnbindCustomOAuth)
			}

			adminRoute := userRoute.Group("/")
			adminRoute.Use(middleware.AdminAuth())
			{
				adminRoute.GET("/", controller.GetAllUsers)
				adminRoute.GET("/topup", controller.GetAllTopUps)
				adminRoute.POST("/topup/complete", controller.AdminCompleteTopUp)
				adminRoute.GET("/redemption", controller.GetAllRedemptionBills)
				adminRoute.GET("/search", controller.SearchUsers)
				adminRoute.GET("/:id/topups", controller.GetUserTopUpsByAdmin)
				adminRoute.GET("/:id/redemptions", controller.GetUserRedemptionBillsByAdmin)
				adminRoute.GET("/:id/oauth/bindings", controller.GetUserOAuthBindingsByAdmin)
				adminRoute.DELETE("/:id/oauth/bindings/:provider_id", controller.UnbindCustomOAuthByAdmin)
				adminRoute.DELETE("/:id/bindings/:binding_type", controller.AdminClearUserBinding)
				adminRoute.GET("/:id", controller.GetUser)
				adminRoute.POST("/", controller.CreateUser)
				adminRoute.POST("/manage", controller.ManageUser)
				adminRoute.PUT("/", controller.UpdateUser)
				adminRoute.DELETE("/:id", controller.DeleteUser)
				adminRoute.DELETE("/:id/reset_passkey", controller.AdminResetPasskey)

				// Admin 2FA routes
				adminRoute.GET("/2fa/stats", controller.Admin2FAStats)
				adminRoute.DELETE("/:id/2fa", controller.AdminDisable2FA)
			}
		}

		riskRoute := apiRouter.Group("/risk")
		riskRoute.Use(middleware.RootAuth())
		riskRoute.Use(middleware.RiskControlRateLimit())
		{
			riskRoute.GET("/users", controller.GetRiskUsers)
			riskRoute.GET("/users/:id/ips", controller.GetRiskUserIPs)
			riskRoute.GET("/ip/summary", controller.GetRiskIPSummary)
			riskRoute.POST("/users/batch-status", controller.BatchRiskUserStatus)
			riskRoute.POST("/ip/batch-status", controller.BatchRiskIPStatus)
			riskRoute.POST("/preview", controller.PreviewRiskFilter)
			riskRoute.POST("/filter-batch-status", controller.BatchRiskFilterStatus)
			riskRoute.POST("/batches/:id/revoke", controller.RevokeRiskBanBatch)
			riskRoute.GET("/batches", controller.ListRiskBanBatches)
			riskRoute.GET("/overview", controller.GetRiskOverview)
			riskRoute.GET("/shared-ips", controller.GetRiskSharedIPs)
			riskRoute.GET("/inviters", controller.GetRiskInviters)
			riskRoute.GET("/inviters/:id/invitees", controller.GetRiskInviterInvitees)
			riskRoute.POST("/inviters/:id/batch-status", controller.BatchRiskInviterStatus)
		}

		// Subscription billing (plans, purchase, admin management)
		subscriptionRoute := apiRouter.Group("/subscription")
		subscriptionRoute.Use(middleware.UserAuth())
		{
			subscriptionRoute.GET("/plans", controller.GetSubscriptionPlans)
			subscriptionRoute.GET("/self", controller.GetSubscriptionSelf)
			subscriptionRoute.PUT("/self/preference", controller.UpdateSubscriptionPreference)
			subscriptionRoute.POST("/epay/pay", middleware.CriticalRateLimit(), controller.SubscriptionRequestEpay)
			subscriptionRoute.POST("/stripe/pay", middleware.CriticalRateLimit(), controller.SubscriptionRequestStripePay)
			subscriptionRoute.POST("/creem/pay", middleware.CriticalRateLimit(), controller.SubscriptionRequestCreemPay)
		}
		subscriptionAdminRoute := apiRouter.Group("/subscription/admin")
		subscriptionAdminRoute.Use(middleware.AdminAuth())
		{
			subscriptionAdminRoute.GET("/plans", controller.AdminListSubscriptionPlans)
			subscriptionAdminRoute.POST("/plans", controller.AdminCreateSubscriptionPlan)
			subscriptionAdminRoute.PUT("/plans/:id", controller.AdminUpdateSubscriptionPlan)
			subscriptionAdminRoute.PATCH("/plans/:id", controller.AdminUpdateSubscriptionPlanStatus)
			subscriptionAdminRoute.POST("/bind", controller.AdminBindSubscription)

			// User subscription management (admin)
			subscriptionAdminRoute.GET("/users/:id/subscriptions", controller.AdminListUserSubscriptions)
			subscriptionAdminRoute.POST("/users/:id/subscriptions", controller.AdminCreateUserSubscription)
			subscriptionAdminRoute.POST("/user_subscriptions/:id/invalidate", controller.AdminInvalidateUserSubscription)
			subscriptionAdminRoute.DELETE("/user_subscriptions/:id", controller.AdminDeleteUserSubscription)
		}

		// Subscription payment callbacks (no auth)
		apiRouter.POST("/subscription/epay/notify", controller.SubscriptionEpayNotify)
		apiRouter.GET("/subscription/epay/notify", controller.SubscriptionEpayNotify)
		apiRouter.GET("/subscription/epay/return", controller.SubscriptionEpayReturn)
		apiRouter.POST("/subscription/epay/return", controller.SubscriptionEpayReturn)
		optionRoute := apiRouter.Group("/option")
		optionRoute.Use(middleware.RootAuth())
		{
			optionRoute.GET("/", controller.GetOptions)
			optionRoute.PUT("/", controller.UpdateOption)
			optionRoute.GET("/channel_affinity_cache", controller.GetChannelAffinityCacheStats)
			optionRoute.DELETE("/channel_affinity_cache", controller.ClearChannelAffinityCache)
			optionRoute.POST("/rest_model_ratio", controller.ResetModelRatio)
			optionRoute.POST("/migrate_console_setting", controller.MigrateConsoleSetting) // 用于迁移检测的旧键，下个版本会删除
		}

		// Custom OAuth provider management (root only)
		customOAuthRoute := apiRouter.Group("/custom-oauth-provider")
		customOAuthRoute.Use(middleware.RootAuth())
		{
			customOAuthRoute.POST("/discovery", controller.FetchCustomOAuthDiscovery)
			customOAuthRoute.GET("/", controller.GetCustomOAuthProviders)
			customOAuthRoute.GET("/:id", controller.GetCustomOAuthProvider)
			customOAuthRoute.POST("/", controller.CreateCustomOAuthProvider)
			customOAuthRoute.PUT("/:id", controller.UpdateCustomOAuthProvider)
			customOAuthRoute.DELETE("/:id", controller.DeleteCustomOAuthProvider)
		}
		performanceRoute := apiRouter.Group("/performance")
		performanceRoute.Use(middleware.RootAuth())
		{
			performanceRoute.GET("/stats", controller.GetPerformanceStats)
			performanceRoute.DELETE("/disk_cache", controller.ClearDiskCache)
			performanceRoute.POST("/reset_stats", controller.ResetPerformanceStats)
			performanceRoute.POST("/gc", controller.ForceGC)
			performanceRoute.GET("/logs", controller.GetLogFiles)
			performanceRoute.DELETE("/logs", controller.CleanupLogFiles)
			performanceRoute.GET("/usage_logs", controller.GetUsageLogCleanupStatus)
			performanceRoute.DELETE("/usage_logs", controller.CleanupUsageLogs)
		}
		ratioSyncRoute := apiRouter.Group("/ratio_sync")
		ratioSyncRoute.Use(middleware.RootAuth())
		{
			ratioSyncRoute.GET("/channels", controller.GetSyncableChannels)
			ratioSyncRoute.POST("/fetch", controller.FetchUpstreamRatios)
		}
		channelRoute := apiRouter.Group("/channel")
		channelRoute.Use(middleware.AdminAuth())
		{
			channelRoute.GET("/", controller.GetAllChannels)
			channelRoute.GET("/search", controller.SearchChannels)
			channelRoute.GET("/models", controller.ChannelListModels)
			channelRoute.GET("/models_enabled", controller.EnabledListModels)
			channelRoute.GET("/:id", controller.GetChannel)
			channelRoute.POST("/:id/key", middleware.RootAuth(), middleware.CriticalRateLimit(), middleware.DisableCache(), middleware.SecureVerificationRequired(), controller.GetChannelKey)
			channelRoute.GET("/test", controller.TestAllChannels)
			channelRoute.GET("/test/:id", controller.TestChannel)
			channelRoute.GET("/update_balance", controller.UpdateAllChannelsBalance)
			channelRoute.GET("/update_balance/:id", controller.UpdateChannelBalance)
			channelRoute.POST("/", controller.AddChannel)
			channelRoute.PUT("/", controller.UpdateChannel)
			channelRoute.DELETE("/disabled", controller.DeleteDisabledChannel)
			channelRoute.POST("/tag/disabled", controller.DisableTagChannels)
			channelRoute.POST("/tag/enabled", controller.EnableTagChannels)
			channelRoute.PUT("/tag", controller.EditTagChannels)
			channelRoute.DELETE("/:id", controller.DeleteChannel)
			channelRoute.POST("/batch", controller.DeleteChannelBatch)
			channelRoute.POST("/fix", controller.FixChannelsAbilities)
			channelRoute.GET("/fetch_models/:id", controller.FetchUpstreamModels)
			channelRoute.POST("/fetch_models", middleware.RootAuth(), controller.FetchModels)
			channelRoute.POST("/codex/oauth/start", controller.StartCodexOAuth)
			channelRoute.POST("/codex/oauth/complete", controller.CompleteCodexOAuth)
			channelRoute.POST("/:id/codex/oauth/start", controller.StartCodexOAuthForChannel)
			channelRoute.POST("/:id/codex/oauth/complete", controller.CompleteCodexOAuthForChannel)
			channelRoute.POST("/:id/codex/refresh", controller.RefreshCodexChannelCredential)
			channelRoute.GET("/:id/codex/usage", controller.GetCodexChannelUsage)
			channelRoute.POST("/ollama/pull", controller.OllamaPullModel)
			channelRoute.POST("/ollama/pull/stream", controller.OllamaPullModelStream)
			channelRoute.DELETE("/ollama/delete", controller.OllamaDeleteModel)
			channelRoute.GET("/ollama/version/:id", controller.OllamaVersion)
			channelRoute.POST("/batch/tag", controller.BatchSetChannelTag)
			channelRoute.GET("/tag/models", controller.GetTagModels)
			channelRoute.POST("/copy/:id", controller.CopyChannel)
			channelRoute.POST("/multi_key/manage", controller.ManageMultiKeys)
			channelRoute.POST("/upstream_updates/apply", controller.ApplyChannelUpstreamModelUpdates)
			channelRoute.POST("/upstream_updates/apply_all", controller.ApplyAllChannelUpstreamModelUpdates)
			channelRoute.POST("/upstream_updates/detect", controller.DetectChannelUpstreamModelUpdates)
			channelRoute.POST("/upstream_updates/detect_all", controller.DetectAllChannelUpstreamModelUpdates)
		}
		tokenRoute := apiRouter.Group("/token")
		tokenRoute.Use(middleware.UserAuth())
		{
			tokenRoute.GET("/", controller.GetAllTokens)
			tokenRoute.GET("/search", middleware.SearchRateLimit(), controller.SearchTokens)
			tokenRoute.GET("/:id", controller.GetToken)
			tokenRoute.POST("/:id/key", middleware.CriticalRateLimit(), middleware.DisableCache(), controller.GetTokenKey)
			tokenRoute.POST("/", controller.AddToken)
			tokenRoute.POST("/batch-create", controller.AddTokenBatch)
			tokenRoute.PUT("/", controller.UpdateToken)
			tokenRoute.DELETE("/:id", controller.DeleteToken)
			tokenRoute.POST("/batch", controller.DeleteTokenBatch)
		}

		usageRoute := apiRouter.Group("/usage")
		usageRoute.Use(middleware.CORS(), middleware.CriticalRateLimit())
		{
			tokenUsageRoute := usageRoute.Group("/token")
			tokenUsageRoute.Use(middleware.TokenAuthReadOnly())
			{
				tokenUsageRoute.GET("/", controller.GetTokenUsage)
			}
		}

		agentRoute := apiRouter.Group("/agent")
		{
			agentRoute.GET("/status", middleware.PermissionAuth(common.PermissionAgentDownlineAssign), controller.GetAgentBootstrapStatus)
			agentRoute.GET("/overview", middleware.AdminAuth(), controller.GetAgentAdminOverview)
			agentRoute.GET("/daily-metrics", middleware.AdminAuth(), controller.GetAgentDailyMetrics)
			agentRoute.POST("/init", middleware.RootAuth(), controller.InitializeAgentModule)
			agentRoute.GET("/self", middleware.UserAuth(), controller.GetAgentSelfSummary)
			agentRoute.GET("/self/daily-metrics", middleware.UserAuth(), controller.GetAgentSelfDailyMetrics)
			agentRoute.GET("/self/leaderboard", middleware.UserAuth(), controller.GetAgentSelfLeaderboard)
			agentRoute.GET("/self/downlines", middleware.UserAuth(), controller.GetAgentSelfDownlines)
			agentRoute.GET("/self/errors/grouped", middleware.UserAuth(), controller.GetAgentSelfGroupedErrorLogs)
			agentRoute.GET("/self/errors/by-error", middleware.UserAuth(), controller.GetAgentSelfErrorGroupsByError)
			agentRoute.GET("/self/errors", middleware.UserAuth(), controller.GetAgentSelfErrorLogs)
			agentRoute.GET("/self/errors/users/:id", middleware.UserAuth(), controller.GetAgentSelfErrorUser)
			agentRoute.GET("/self/errors/users/:id/redemptions", middleware.UserAuth(), controller.GetAgentSelfErrorUserRedemptions)
			agentRoute.GET("/self/errors/users/:id/handling", middleware.UserAuth(), controller.GetAgentSelfErrorUserHandling)
			agentRoute.POST("/self/errors/users/:id/handle", middleware.UserAuth(), controller.HandleAgentSelfErrorUser)
			agentRoute.POST("/self/errors/batch-handle", middleware.UserAuth(), controller.BatchHandleAgentSelfErrorUsers)
			agentRoute.POST("/self/upgrade-request", middleware.UserAuth(), controller.CreateAgentUpgradeRequest)
			agentRoute.POST("/self/withdraw-request", middleware.UserAuth(), controller.CreateAgentWithdrawRequest)
			agentRoute.GET("/self/withdraw-requests", middleware.UserAuth(), controller.GetAgentSelfWithdrawRequests)
			agentRoute.GET("/self/promo-links", middleware.UserAuth(), controller.GetAgentSelfPromoLinks)
			agentRoute.GET("/self/promo-link-stats", middleware.UserAuth(), controller.GetAgentSelfPromoLinkStats)
			agentRoute.POST("/self/promo-link", middleware.UserAuth(), controller.CreateAgentSelfPromoLink)
			agentRoute.DELETE("/self/promo-link/:id", middleware.UserAuth(), controller.DeleteAgentSelfPromoLink)
			agentRoute.GET("/self/rebates", middleware.UserAuth(), controller.GetAgentSelfRebateRecords)
			agentRoute.GET("/self/adjustments", middleware.UserAuth(), controller.GetAgentSelfAdjustments)
			agentRoute.GET("/groups", middleware.AdminAuth(), controller.GetAgentRebateGroups)
			agentRoute.GET("/promo-link-stats", middleware.AdminAuth(), controller.GetAgentPromoLinkStats)
			agentRoute.GET("/downlines", middleware.PermissionAuth(common.PermissionAgentDownlineTransfer), controller.GetAgentDownlineUsers)
			agentRoute.GET("/withdraw-requests", middleware.AdminAuth(), controller.GetAgentWithdrawRequests)
			agentRoute.GET("/withdraw-requests/export", middleware.AdminAuth(), controller.ExportAgentWithdrawRequests)
			agentRoute.POST("/withdraw-requests/import", middleware.AdminAuth(), controller.ImportAgentWithdrawResults)
			agentRoute.GET("/upgrade-requests", middleware.AdminAuth(), controller.GetAgentUpgradeRequests)
			agentRoute.GET("/promo-links", middleware.AdminAuth(), controller.GetAgentPromoLinks)
			agentRoute.POST("/group", middleware.AdminAuth(), controller.UpsertAgentRebateGroup)
			agentRoute.GET("/profiles", middleware.PermissionAuth(common.PermissionAgentDownlineAssign), controller.GetAgentProfiles)
			agentRoute.POST("/promo-link", middleware.AdminAuth(), controller.UpsertAgentPromoLink)
			agentRoute.POST("/profile", middleware.AdminAuth(), controller.UpsertAgentProfile)
			agentRoute.POST("/adjust", middleware.PermissionAuth(common.PermissionAgentBalanceAdjust), controller.AdjustAgentBalance)
			agentRoute.POST("/downline/assign", middleware.PermissionAuth(common.PermissionAgentDownlineAssign), controller.AssignAgentDownlineUser)
			agentRoute.POST("/downline/transfer", middleware.PermissionAuth(common.PermissionAgentDownlineTransfer), controller.TransferAgentDownlineUser)
			agentRoute.POST("/downline/change", middleware.PermissionAuth(common.PermissionAgentDownlineTransfer), controller.ChangeAgentDownlineUser)
			agentRoute.POST("/upgrade-request/:id/review", middleware.AdminAuth(), controller.ReviewAgentUpgradeRequest)
			agentRoute.DELETE("/group/:id", middleware.AdminAuth(), controller.DeleteAgentRebateGroup)
			agentRoute.DELETE("/promo-link/:id", middleware.AdminAuth(), controller.DeleteAgentPromoLink)
			agentRoute.GET("/adjustments", middleware.PermissionAuth(common.PermissionAgentBalanceAdjust), controller.GetAgentAdjustments)
		}

		redemptionRoute := apiRouter.Group("/redemption")
		{
			redemptionRoute.GET("/", middleware.PermissionAuth(common.PermissionRedemptionRead), controller.GetAllRedemptions)
			redemptionRoute.GET("/search", middleware.PermissionAuth(common.PermissionRedemptionRead), controller.SearchRedemptions)
			redemptionRoute.GET("/:id", middleware.PermissionAuth(common.PermissionRedemptionRead), controller.GetRedemption)
			redemptionRoute.POST("/", middleware.PermissionAuth(common.PermissionRedemptionManage), controller.AddRedemption)
			redemptionRoute.PUT("/", middleware.PermissionAuth(common.PermissionRedemptionDisable), controller.UpdateRedemption)
			redemptionRoute.DELETE("/invalid", middleware.PermissionAuth(common.PermissionRedemptionManage), controller.DeleteInvalidRedemption)
			redemptionRoute.DELETE("/:id", middleware.PermissionAuth(common.PermissionRedemptionDelete), controller.DeleteRedemption)
		}
		supportRoute := apiRouter.Group("/support")
		supportRoute.Use(middleware.PermissionAuth(common.PermissionUserQuotaDecrease))
		{
			supportRoute.GET("/users", controller.GetSupportUsers)
			supportRoute.GET("/users/search", controller.SearchSupportUsers)
			supportRoute.GET("/users/:id", controller.GetSupportUser)
			supportRoute.GET("/users/:id/redemptions", controller.GetSupportUserRedemptionBills)
			supportRoute.POST("/users/:id/quota/adjust", controller.SupportAdjustUserQuota)
			supportRoute.POST("/users/:id/quota/decrease", controller.SupportDecreaseUserQuota)
			supportRoute.POST("/error-users/batch-handle", middleware.PermissionAuth(common.PermissionErrorLogHandle), controller.BatchHandleErrorUsers)
			supportRoute.POST("/error-users/:user_id/handle", middleware.PermissionAuth(common.PermissionErrorLogHandle), controller.HandleErrorUser)
			supportRoute.GET("/error-users/:user_id/handling", middleware.PermissionAuth(common.PermissionErrorLogRead), controller.GetErrorUserHandling)
		}
		apiRouter.GET("/support/appearance", controller.GetSupportChatAppearance)
		supportChatRoute := apiRouter.Group("/support")
		supportChatRoute.Use(middleware.UserAuth())
		{
			supportChatRoute.GET("/conversation/current", controller.GetCurrentSupportConversation)
			supportChatRoute.POST("/conversation", controller.CreateSupportConversation)
			supportChatRoute.GET("/conversation/:id/messages", controller.GetSupportConversationMessages)
			supportChatRoute.POST("/conversation/:id/messages", controller.SendSupportConversationMessage)
			supportChatRoute.POST("/conversation/:id/read", controller.MarkSupportConversationRead)
			supportChatRoute.POST("/conversation/:id/close", controller.CloseSupportConversation)
			supportChatRoute.GET("/attachments/:id", controller.GetSupportAttachment)
		}
		supportAdminRoute := apiRouter.Group("/support/admin")
		supportAdminRoute.Use(middleware.PermissionAuth(common.PermissionSupportReply))
		{
			supportAdminRoute.GET("/conversations", controller.ListAdminSupportConversations)
			supportAdminRoute.GET("/conversations/:id/messages", controller.AdminGetSupportConversationMessages)
			supportAdminRoute.POST("/conversations/:id/messages", controller.AdminSendSupportMessage)
			supportAdminRoute.POST("/conversations/:id/claim", controller.AdminClaimSupportConversation)
			supportAdminRoute.POST("/conversations/:id/close", controller.AdminCloseSupportConversation)
			supportAdminRoute.POST("/conversations/:id/read", controller.AdminMarkSupportConversationRead)
			supportAdminRoute.GET("/unread", controller.AdminSupportUnreadCount)
		}
		supportAdminSettingsRoute := apiRouter.Group("/support/admin/settings")
		supportAdminSettingsRoute.Use(middleware.PermissionAuth(common.PermissionSupportManage))
		{
			supportAdminSettingsRoute.GET("", controller.GetSupportChatSettings)
			supportAdminSettingsRoute.PUT("", controller.UpdateSupportChatSettings)
		}
		logRoute := apiRouter.Group("/log")
		logRoute.GET("/", middleware.AdminAuth(), controller.GetAllLogs)
		logRoute.DELETE("/", middleware.AdminAuth(), controller.DeleteHistoryLogs)
		logRoute.GET("/stat", middleware.AdminAuth(), controller.GetLogsStat)
		logRoute.GET("/self/stat", middleware.UserAuth(), controller.GetLogsSelfStat)
		logRoute.GET("/channel_affinity_usage_cache", middleware.AdminAuth(), controller.GetChannelAffinityUsageCacheStats)
		logRoute.GET("/search", middleware.AdminAuth(), controller.SearchAllLogs)
		logRoute.GET("/self", middleware.UserAuth(), controller.GetUserLogs)
		logRoute.GET("/self/search", middleware.UserAuth(), middleware.SearchRateLimit(), controller.SearchUserLogs)
		logRoute.GET("/errors", middleware.PermissionAuth(common.PermissionErrorLogRead), controller.GetErrorLogs)
		logRoute.GET("/errors/grouped", middleware.PermissionAuth(common.PermissionErrorLogRead), controller.GetGroupedErrorLogs)
		logRoute.GET("/errors/by-error", middleware.PermissionAuth(common.PermissionErrorLogRead), controller.GetErrorLogsGroupedByError)
		logRoute.GET("/errors/agent-summary", middleware.RootAuth(), controller.GetAgentErrorSummary)

		dataRoute := apiRouter.Group("/data")
		dataRoute.GET("/", middleware.AdminAuth(), controller.GetAllQuotaDates)
		dataRoute.GET("/self", middleware.UserAuth(), controller.GetUserQuotaDates)

		logRoute.Use(middleware.CORS(), middleware.CriticalRateLimit())
		{
			logRoute.GET("/token", middleware.TokenAuthReadOnly(), controller.GetLogByKey)
		}
		groupRoute := apiRouter.Group("/group")
		groupRoute.Use(middleware.AdminAuth())
		{
			groupRoute.GET("/", controller.GetGroups)
		}

		prefillGroupRoute := apiRouter.Group("/prefill_group")
		prefillGroupRoute.Use(middleware.AdminAuth())
		{
			prefillGroupRoute.GET("/", controller.GetPrefillGroups)
			prefillGroupRoute.POST("/", controller.CreatePrefillGroup)
			prefillGroupRoute.PUT("/", controller.UpdatePrefillGroup)
			prefillGroupRoute.DELETE("/:id", controller.DeletePrefillGroup)
		}

		mjRoute := apiRouter.Group("/mj")
		mjRoute.GET("/self", middleware.UserAuth(), controller.GetUserMidjourney)
		mjRoute.GET("/", middleware.AdminAuth(), controller.GetAllMidjourney)

		aiConsoleFileRoute := apiRouter.Group("/ai-console/files")
		aiConsoleFileRoute.Use(middleware.UserAuth())
		{
			aiConsoleFileRoute.POST("/parse", controller.ParseAIConsoleFile)
		}

		aiImageTaskRoute := apiRouter.Group("/ai-image/tasks")
		aiImageTaskRoute.Use(middleware.UserAuth())
		{
			aiImageTaskRoute.POST("", controller.CreateImageTask)
			aiImageTaskRoute.GET("", controller.GetUserImageTasks)
			aiImageTaskRoute.DELETE("/history", controller.DeleteUserCompletedImageTasks)
			aiImageTaskRoute.GET(":task_id", controller.GetUserImageTask)
			aiImageTaskRoute.DELETE(":task_id", controller.DeleteUserImageTask)
		}

		aiImagePromptFavoriteRoute := apiRouter.Group("/ai-image/prompt-favorites")
		aiImagePromptFavoriteRoute.Use(middleware.UserAuth())
		{
			aiImagePromptFavoriteRoute.GET("", controller.ListImagePromptFavorites)
			aiImagePromptFavoriteRoute.POST("", controller.CreateImagePromptFavorite)
			aiImagePromptFavoriteRoute.PUT("/:id", controller.UpdateImagePromptFavorite)
			aiImagePromptFavoriteRoute.POST("/:id/use", controller.UseImagePromptFavorite)
			aiImagePromptFavoriteRoute.DELETE("/:id", controller.DeleteImagePromptFavorite)
		}

		aiEcommerceWorkflowRoute := apiRouter.Group("/ai-ecommerce/workflows")
		aiEcommerceWorkflowRoute.Use(middleware.UserAuth())
		{
			aiEcommerceWorkflowRoute.POST("", controller.CreateEcommerceWorkflow)
			aiEcommerceWorkflowRoute.GET("", controller.ListUserEcommerceWorkflows)
			aiEcommerceWorkflowRoute.GET("/:workflow_id", controller.GetUserEcommerceWorkflow)
			aiEcommerceWorkflowRoute.POST("/:workflow_id/confirm", controller.ConfirmEcommerceWorkflow)
			aiEcommerceWorkflowRoute.POST("/:workflow_id/segments/:segment_key/redraw", controller.RedrawEcommerceWorkflowSegment)
		}

		aiImageProxyRoute := apiRouter.Group("/ai-image")
		aiImageProxyRoute.Use(middleware.UserAuth())
		{
			aiImageProxyRoute.GET("download/:task_id", controller.ProxyImageDownload)
			aiImageProxyRoute.GET("proxy/:task_id", controller.ProxyImageData)
		}
		aiVideoRoute := apiRouter.Group("/ai-video")
		aiVideoRoute.Use(middleware.UserAuth())
		{
			aiVideoRoute.GET("/models", controller.GetAIVideoModels)
			aiVideoRoute.POST("/videos", controller.PrepareAIVideoRelayContext(), controller.RelayTask)
			aiVideoRoute.GET("/videos/:task_id", controller.FetchAIVideoTask)
		}
		aiImageAdminRoute := apiRouter.Group("/admin/ai-image")
		aiImageAdminRoute.Use(middleware.AdminAuth())
		{
			aiImageAdminRoute.GET("/tasks", controller.GetAllImageTasks)
			aiImageAdminRoute.GET("/stats", controller.GetImageTaskStats)
			aiImageAdminRoute.GET("/daily-stats", controller.GetAIImageDailyStats)
			aiImageAdminRoute.POST("/test-s3", controller.TestS3Connection)
		}
		aiVideoAdminRoute := apiRouter.Group("/admin/ai-video")
		aiVideoAdminRoute.Use(middleware.AdminAuth())
		{
			aiVideoAdminRoute.GET("/models", controller.GetAdminAIVideoModels)
			aiVideoAdminRoute.PUT("/models", controller.UpdateAdminAIVideoModels)
		}
		aiEcommerceAdminRoute := apiRouter.Group("/admin/ai-ecommerce")
		aiEcommerceAdminRoute.Use(middleware.AdminAuth())
		{
			aiEcommerceAdminRoute.GET("/workflows", controller.GetAllEcommerceWorkflows)
		}
		adminAnalyticsRoute := apiRouter.Group("/admin/analytics")
		adminAnalyticsRoute.Use(middleware.AdminAuth())
		{
			adminAnalyticsRoute.GET("/overview", controller.GetAdminAnalyticsOverview)
			adminAnalyticsRoute.GET("/inactive-users", controller.GetInactiveUserAnalytics)
		}

		taskRoute := apiRouter.Group("/task")
		{
			taskRoute.GET("/self", middleware.UserAuth(), controller.GetUserTask)
			taskRoute.GET("/", middleware.AdminAuth(), controller.GetAllTask)
		}

		vendorRoute := apiRouter.Group("/vendors")
		vendorRoute.Use(middleware.AdminAuth())
		{
			vendorRoute.GET("/", controller.GetAllVendors)
			vendorRoute.GET("/search", controller.SearchVendors)
			vendorRoute.GET("/:id", controller.GetVendorMeta)
			vendorRoute.POST("/", controller.CreateVendorMeta)
			vendorRoute.PUT("/", controller.UpdateVendorMeta)
			vendorRoute.PUT("/:id/marketplace-threshold", controller.UpdateVendorMarketplaceThreshold)
			vendorRoute.DELETE("/:id", controller.DeleteVendorMeta)
		}

		modelsRoute := apiRouter.Group("/models")
		modelsRoute.Use(middleware.AdminAuth())
		{
			modelsRoute.GET("/sync_upstream/preview", controller.SyncUpstreamPreview)
			modelsRoute.POST("/sync_upstream", controller.SyncUpstreamModels)
			modelsRoute.GET("/missing", controller.GetMissingModels)
			modelsRoute.GET("/", controller.GetAllModelsMeta)
			modelsRoute.GET("/search", controller.SearchModelsMeta)
			modelsRoute.GET("/:id", controller.GetModelMeta)
			modelsRoute.POST("/", controller.CreateModelMeta)
			modelsRoute.PUT("/", controller.UpdateModelMeta)
			modelsRoute.DELETE("/:id", controller.DeleteModelMeta)
		}

		// Deployments (model deployment management)
		deploymentsRoute := apiRouter.Group("/deployments")
		deploymentsRoute.Use(middleware.AdminAuth())
		{
			deploymentsRoute.GET("/settings", controller.GetModelDeploymentSettings)
			deploymentsRoute.POST("/settings/test-connection", controller.TestIoNetConnection)
			deploymentsRoute.GET("/", controller.GetAllDeployments)
			deploymentsRoute.GET("/search", controller.SearchDeployments)
			deploymentsRoute.POST("/test-connection", controller.TestIoNetConnection)
			deploymentsRoute.GET("/hardware-types", controller.GetHardwareTypes)
			deploymentsRoute.GET("/locations", controller.GetLocations)
			deploymentsRoute.GET("/available-replicas", controller.GetAvailableReplicas)
			deploymentsRoute.POST("/price-estimation", controller.GetPriceEstimation)
			deploymentsRoute.GET("/check-name", controller.CheckClusterNameAvailability)
			deploymentsRoute.POST("/", controller.CreateDeployment)

			deploymentsRoute.GET("/:id", controller.GetDeployment)
			deploymentsRoute.GET("/:id/logs", controller.GetDeploymentLogs)
			deploymentsRoute.GET("/:id/containers", controller.ListDeploymentContainers)
			deploymentsRoute.GET("/:id/containers/:container_id", controller.GetContainerDetails)
			deploymentsRoute.PUT("/:id", controller.UpdateDeployment)
			deploymentsRoute.PUT("/:id/name", controller.UpdateDeploymentName)
			deploymentsRoute.POST("/:id/extend", controller.ExtendDeployment)
			deploymentsRoute.DELETE("/:id", controller.DeleteDeployment)
		}
	}
}
