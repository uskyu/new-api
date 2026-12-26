package model

import (
	"fmt"

	"github.com/QuantumNous/new-api/common"
)

type Migration interface {
	Name() string
	Run() error
}

type MigrationRunner struct{}

func NewMigrationRunner() *MigrationRunner {
	return &MigrationRunner{}
}

func (r *MigrationRunner) RunAll(migrations ...Migration) error {
	for _, migration := range migrations {
		if migration == nil {
			continue
		}
		if err := migration.Run(); err != nil {
			return fmt.Errorf("run migration %s: %w", migration.Name(), err)
		}
	}
	return nil
}

type namedMigration struct {
	name string
	run  func() error
}

func (m namedMigration) Name() string {
	return m.name
}

func (m namedMigration) Run() error {
	if m.run == nil {
		return nil
	}
	return m.run()
}

func CoreSchemaModels() []interface{} {
	return []interface{}{
		&Channel{},
		&Token{},
		&User{},
		&UserIPRecord{},
		&UserBanBatch{},
		&AuthFlow{},
		&AgentRebateGroup{},
		&AgentProfile{},
		&AgentPromoLink{},
		&AgentRebateRecord{},
		&AgentRedemptionRebateRecord{},
		&AgentRebateAdjustment{},
		&AgentRelationship{},
		&AgentUpgradeRequest{},
		&AgentWithdrawAccount{},
		&AgentWithdrawRequest{},
		&AgentBalanceLedger{},
		&PasskeyCredential{},
		&Option{},
		&Redemption{},
		&Ability{},
		&Log{},
		&Midjourney{},
		TopUpSchemaModel(DB),
		&QuotaData{},
		&Task{},
		&ImageTask{},
		&ImagePromptFavorite{},
		&EcommerceWorkflow{},
		&EcommerceWorkflowSegment{},
		&Model{},
		&Vendor{},
		&PrefillGroup{},
		&Setup{},
		&TwoFA{},
		&TwoFABackupCode{},
		&Checkin{},
		&SubscriptionOrder{},
		&UserSubscription{},
		&SubscriptionPreConsumeRecord{},
		&CustomOAuthProvider{},
		&UserOAuthBinding{},
		&SupportConversation{},
		&SupportMessage{},
		&SupportMessageAttachment{},
		&ErrorUserHandlingState{},
		&ErrorUserHandlingHistory{},
	}
}

func runCompatMigrations(migrations ...Migration) error {
	return NewMigrationRunner().RunAll(migrations...)
}

func preSchemaCompatMigrations() []Migration {
	return []Migration{
		namedMigration{
			name: "top_up_status_schema",
			run:  func() error { return checkTopUpStatusSchema(DB) },
		},
		namedMigration{
			name: "subscription_plan_price_amount",
			run: func() error {
				migrateSubscriptionPlanPriceAmount()
				return nil
			},
		},
		namedMigration{
			name: "token_model_limits_to_text",
			run:  migrateTokenModelLimitsToText,
		},
		namedMigration{
			name: "users_created_at_column",
			run:  ensureUserCreatedAtColumn,
		},
		namedMigration{
			name: "users_last_api_activity_at_column",
			run:  ensureUserLastAPIActivityAtColumn,
		},
	}
}

func postSchemaCompatMigrations() []Migration {
	return []Migration{
		namedMigration{
			name: "users_last_api_activity_at_initialization",
			run:  ensureUserLastAPIActivityAtColumn,
		},
		namedMigration{
			name: "subscription_plan_schema",
			run: func() error {
				if common.UsingSQLite {
					return ensureSubscriptionPlanTableSQLite()
				}
				return DB.AutoMigrate(&SubscriptionPlan{})
			},
		},
	}
}
