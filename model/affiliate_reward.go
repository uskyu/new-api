package model

import (
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	InviteRewardStatusIneligible = 0
	InviteRewardStatusPending    = 1
	InviteRewardStatusRewarded   = 2
	InviteRewardStatusInvalid    = 3
)

// AffiliateReward stores the quota snapshots for a single invite relation.
// New rows are incremental; old aff_quota balances remain legacy withdrawable
// credit and are not reconstructed into this ledger.
type AffiliateReward struct {
	Id                     int   `json:"id"`
	InviterId              int   `json:"inviter_id" gorm:"index"`
	InviteeId              int   `json:"invitee_id" gorm:"uniqueIndex"`
	InviterQuota           int   `json:"inviter_quota"`
	InviteeQuota           int   `json:"invitee_quota"`
	InviterRewardEligible  bool  `json:"inviter_reward_eligible"`
	InviterRewardGranted   bool  `json:"inviter_reward_granted"`
	InviterRewardGrantedAt int64 `json:"inviter_reward_granted_at"`
	InviteeRewardGranted   bool  `json:"invitee_reward_granted"`
	InviteeRewardGrantedAt int64 `json:"invitee_reward_granted_at"`
	InviterWithdrawn       int   `json:"inviter_withdrawn"`
	UnlockedAt             int64 `json:"unlocked_at" gorm:"index"`
	CreatedAt              int64 `json:"created_at" gorm:"autoCreateTime"`
}

type AffiliateRule struct {
	InviteeRewardRequireRecharge          bool `json:"invitee_reward_require_recharge"`
	InviterWithdrawRequireInviteeRecharge bool `json:"inviter_withdraw_require_invitee_recharge"`
	UnrechargedWithdrawRatio              int  `json:"unrecharged_withdraw_ratio"`
	RechargedWithdrawRatio                int  `json:"recharged_withdraw_ratio"`
}

type AffiliateWithdrawable struct {
	Withdrawable         int           `json:"withdrawable"`
	Locked               int           `json:"locked"`
	UnlockedRemaining    int           `json:"unlocked_remaining"`
	LockedRemaining      int           `json:"locked_remaining"`
	LegacyRemaining      int           `json:"legacy_remaining"`
	LockedTotal          int           `json:"locked_total"`
	PendingInviteeReward int           `json:"pending_invitee_reward"`
	Rule                 AffiliateRule `json:"rule"`
}

func (AffiliateReward) TableName() string { return "affiliate_rewards" }

func currentAffiliateRule() AffiliateRule {
	setting := operation_setting.GetAffiliateSetting()
	return AffiliateRule{
		InviteeRewardRequireRecharge:          setting.InviteeRewardRequireRecharge,
		InviterWithdrawRequireInviteeRecharge: setting.InviterWithdrawRequireInviteeRecharge,
		UnrechargedWithdrawRatio:              setting.UnrechargedWithdrawRatio,
		RechargedWithdrawRatio:                setting.RechargedWithdrawRatio,
	}
}

// inviteUser creates an invite ledger record. Ineligible OAuth invites keep
// their invitee-side policy but do not create inviter quota or count.
func inviteUser(inviterId, inviteeId int, inviterEligible bool) error {
	if inviterId <= 0 || inviteeId <= 0 {
		return errors.New("invalid invite relation")
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var inviter User
		if err := tx.Select("id").First(&inviter, inviterId).Error; err != nil {
			return err
		}
		var existing AffiliateReward
		if err := tx.Where("invitee_id = ?", inviteeId).First(&existing).Error; err == nil {
			return nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		reward := AffiliateReward{
			InviterId:             inviterId,
			InviteeId:             inviteeId,
			InviterRewardEligible: inviterEligible,
			InviteeQuota:          common.QuotaForInvitee,
			InviterQuota:          0,
		}
		if inviterEligible {
			reward.InviterQuota = common.QuotaForInviter
		}
		setting := operation_setting.GetAffiliateSetting()
		if !setting.InviteeRewardRequireRecharge {
			reward.InviteeRewardGranted = true
			reward.InviteeRewardGrantedAt = common.GetTimestamp()
		}
		created := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "invitee_id"}}, DoNothing: true}).Create(&reward)
		if created.Error != nil {
			return created.Error
		}
		if created.RowsAffected == 0 || !reward.InviteeRewardGranted || reward.InviteeQuota <= 0 {
			return nil
		}
		result := tx.Model(&User{}).
			Where("id = ? AND quota <= ?", inviteeId, common.MaxWalletQuota-reward.InviteeQuota).
			Update("quota", gorm.Expr("quota + ?", reward.InviteeQuota))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrWalletQuotaLimitExceeded
		}
		return nil
	})
}

// computeAffiliateWithdrawable applies current withdrawal ratios to the new
// ledger entries and keeps any balance not represented by granted ledger rows
// fully withdrawable as legacy aff_quota.
func computeAffiliateWithdrawable(affQuota int, records []AffiliateReward) *AffiliateWithdrawable {
	setting := operation_setting.GetAffiliateSetting()
	lockedRatio := setting.LockedRatio()
	unlockedRatio := setting.UnlockedRatio()
	var unlockedTotal, unlockedWithdrawn, lockedTotal, lockedWithdrawn int
	var ledgerRemaining, pendingInviteeReward int

	for _, record := range records {
		if !record.InviteeRewardGranted && record.InviteeQuota > 0 {
			pendingInviteeReward += record.InviteeQuota
		}
		if !record.InviterRewardGranted {
			continue
		}
		remaining := record.InviterQuota - record.InviterWithdrawn
		if remaining < 0 {
			remaining = 0
		}
		ledgerRemaining += remaining
		if record.UnlockedAt > 0 {
			unlockedTotal += record.InviterQuota
			unlockedWithdrawn += record.InviterWithdrawn
		} else {
			lockedTotal += record.InviterQuota
			lockedWithdrawn += record.InviterWithdrawn
		}
	}

	unlockedRemaining := unlockedTotal*unlockedRatio/100 - unlockedWithdrawn
	if unlockedRemaining < 0 {
		unlockedRemaining = 0
	}
	lockedLimit := lockedTotal * lockedRatio / 100
	lockedRemaining := lockedLimit - lockedWithdrawn
	if lockedRemaining < 0 {
		lockedRemaining = 0
	}
	legacyRemaining := affQuota - ledgerRemaining
	if legacyRemaining < 0 {
		legacyRemaining = 0
	}
	withdrawable := legacyRemaining + unlockedRemaining + lockedRemaining
	if withdrawable > affQuota {
		withdrawable = affQuota
	}
	if withdrawable < 0 {
		withdrawable = 0
	}
	locked := affQuota - withdrawable
	if locked < 0 {
		locked = 0
	}
	return &AffiliateWithdrawable{
		Withdrawable:         withdrawable,
		Locked:               locked,
		UnlockedRemaining:    unlockedRemaining,
		LockedRemaining:      lockedRemaining,
		LegacyRemaining:      legacyRemaining,
		LockedTotal:          lockedTotal,
		PendingInviteeReward: pendingInviteeReward,
		Rule:                 currentAffiliateRule(),
	}
}

func GetAffiliateWithdrawable(userId int) (*AffiliateWithdrawable, error) {
	if userId <= 0 {
		return nil, errors.New("user id is empty")
	}
	user, err := GetUserById(userId, false)
	if err != nil {
		return nil, err
	}
	records := make([]AffiliateReward, 0)
	if err := DB.Where("inviter_id = ?", userId).Order("id asc").Find(&records).Error; err != nil {
		return nil, err
	}
	return computeAffiliateWithdrawable(user.AffQuota, records), nil
}

func allocateAffiliateWithdrawal(tx *gorm.DB, records []AffiliateReward, quota int) error {
	remaining := quota
	setting := operation_setting.GetAffiliateSetting()
	var unlockedTotal, unlockedWithdrawn, lockedTotal, lockedWithdrawn int
	for _, record := range records {
		if !record.InviterRewardGranted {
			continue
		}
		if record.UnlockedAt > 0 {
			unlockedTotal += record.InviterQuota
			unlockedWithdrawn += record.InviterWithdrawn
		} else {
			lockedTotal += record.InviterQuota
			lockedWithdrawn += record.InviterWithdrawn
		}
	}
	unlockedBudget := unlockedTotal*setting.UnlockedRatio()/100 - unlockedWithdrawn
	if unlockedBudget < 0 {
		unlockedBudget = 0
	}
	lockedBudget := lockedTotal*setting.LockedRatio()/100 - lockedWithdrawn
	if lockedBudget < 0 {
		lockedBudget = 0
	}
	apply := func(record *AffiliateReward, limit int) error {
		if remaining <= 0 || limit <= record.InviterWithdrawn {
			return nil
		}
		available := limit - record.InviterWithdrawn
		if available > remaining {
			available = remaining
		}
		nextWithdrawn := record.InviterWithdrawn + available
		if err := tx.Model(&AffiliateReward{}).
			Where("id = ? AND inviter_reward_granted = ?", record.Id, true).
			Update("inviter_withdrawn", nextWithdrawn).Error; err != nil {
			return err
		}
		remaining -= available
		return nil
	}

	// Use stable id ordering and consume already-unlocked rewards first. Budgets
	// are computed per pool so fractional ratios across small rows are not lost
	// to per-row rounding.
	for i := range records {
		if remaining <= 0 || unlockedBudget <= 0 {
			break
		}
		record := &records[i]
		if !record.InviterRewardGranted || record.UnlockedAt == 0 {
			continue
		}
		limit := record.InviterQuota
		before := remaining
		if err := apply(record, limit); err != nil {
			return err
		}
		unlockedBudget -= before - remaining
	}
	for i := range records {
		if remaining <= 0 || lockedBudget <= 0 {
			break
		}
		record := &records[i]
		if !record.InviterRewardGranted || record.UnlockedAt > 0 {
			continue
		}
		limit := record.InviterQuota
		before := remaining
		if err := apply(record, limit); err != nil {
			return err
		}
		lockedBudget -= before - remaining
	}
	if remaining > 0 {
		// The remaining portion is backed by legacy aff_quota and needs no ledger row.
		return nil
	}
	return nil
}

type affiliateGrant struct {
	userId int
	quota  int
}

func settleAffiliateRewardsInTx(tx *gorm.DB, userId int) ([]affiliateGrant, error) {
	grants := make([]affiliateGrant, 0)
	if userId <= 0 {
		return grants, errors.New("user id is empty")
	}
	var user User
	if err := lockForUpdate(tx).Where("id = ?", userId).First(&user).Error; err != nil {
		return grants, err
	}
	rewards := make([]AffiliateReward, 0)
	if err := lockForUpdate(tx).Where("invitee_id = ? AND unlocked_at = 0", userId).Order("id asc").Find(&rewards).Error; err != nil {
		return grants, err
	}
	if len(rewards) == 0 {
		return grants, nil
	}
	now := common.GetTimestamp()
	for i := range rewards {
		reward := &rewards[i]
		unlock := tx.Model(&AffiliateReward{}).
			Where("id = ? AND unlocked_at = 0", reward.Id).
			Update("unlocked_at", now)
		if unlock.Error != nil {
			return grants, unlock.Error
		}
		if unlock.RowsAffected == 0 || reward.InviteeRewardGranted || reward.InviteeQuota <= 0 || !operation_setting.GetAffiliateSetting().InviteeRewardRequireRecharge {
			continue
		}
		grant := tx.Model(&AffiliateReward{}).
			Where("id = ? AND invitee_reward_granted = ?", reward.Id, false).
			Updates(map[string]any{"invitee_reward_granted": true, "invitee_reward_granted_at": now})
		if grant.Error != nil {
			return grants, grant.Error
		}
		if grant.RowsAffected == 0 {
			continue
		}
		result := tx.Model(&User{}).
			Where("id = ? AND quota <= ?", userId, common.MaxWalletQuota-reward.InviteeQuota).
			Update("quota", gorm.Expr("quota + ?", reward.InviteeQuota))
		if result.Error != nil {
			return grants, result.Error
		}
		if result.RowsAffected != 1 {
			return grants, ErrWalletQuotaLimitExceeded
		}
		grants = append(grants, affiliateGrant{userId: userId, quota: reward.InviteeQuota})
	}
	return grants, nil
}

func SettleAffiliateRewards(userId int) error {
	var grants []affiliateGrant
	if err := DB.Transaction(func(tx *gorm.DB) error {
		var err error
		grants, err = settleAffiliateRewardsInTx(tx, userId)
		return err
	}); err != nil {
		return err
	}
	for _, grant := range grants {
		RecordLog(grant.userId, LogTypeSystem, common.NewMessage("受邀奖励已解锁，充值后发放 {{quota}}", map[string]any{"quota": logger.LogQuota(grant.quota)}))
	}
	return nil
}

// SettleAffiliateRewardsByTopUp rechecks the persisted successful EPAY order
// before settling the invitee's recharge-gated rewards. It is safe to call only
// after this request wins the pending-to-success transition.
func SettleAffiliateRewardsByTopUp(tradeNo string) error {
	if tradeNo == "" {
		return errors.New("top-up trade number is empty")
	}
	var topUp TopUp
	if err := DB.Select("user_id", "status", "payment_provider").Where("trade_no = ?", tradeNo).First(&topUp).Error; err != nil {
		return err
	}
	if topUp.Status != common.TopUpStatusSuccess || topUp.PaymentProvider != PaymentProviderEpay {
		return nil
	}
	return SettleAffiliateRewards(topUp.UserId)
}

// ActivatePendingInviteReward grants one password invite's inviter reward on
// that invitee's first successful model call. The invite quota snapshot and
// ledger flag make the transition idempotent across retries and worker races.
func ActivatePendingInviteReward(userId int, firstCallAt int64) (int, int, error) {
	if userId <= 0 {
		return 0, 0, nil
	}
	if firstCallAt <= 0 {
		firstCallAt = time.Now().Unix()
	}
	inviterId, inviterQuota := 0, 0
	err := DB.Transaction(func(tx *gorm.DB) error {
		var invitee User
		if err := tx.Select("id, inviter_id, invite_reward_status").First(&invitee, userId).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if invitee.InviteRewardStatus != InviteRewardStatusPending || invitee.InviterId <= 0 {
			return nil
		}
		// Match affiliate transfers: lock inviter before touching its ledger.
		var inviter User
		if err := lockForUpdate(tx).Select("id").First(&inviter, invitee.InviterId).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return tx.Model(&User{}).Where("id = ? AND invite_reward_status = ?", userId, InviteRewardStatusPending).
					Updates(map[string]any{"invite_reward_status": InviteRewardStatusInvalid, "first_model_call_at": firstCallAt}).Error
			}
			return err
		}
		// Re-read invite status after taking the inviter lock so a concurrent
		// successful call cannot turn the completed state into an invalid one.
		if err := lockForUpdate(tx).Select("id, inviter_id, invite_reward_status").First(&invitee, userId).Error; err != nil {
			return err
		}
		if invitee.InviteRewardStatus != InviteRewardStatusPending || invitee.InviterId != inviter.Id {
			return nil
		}
		var reward AffiliateReward
		if err := lockForUpdate(tx).Where("inviter_id = ? AND invitee_id = ? AND inviter_reward_eligible = ? AND inviter_reward_granted = ?", inviter.Id, userId, true, false).First(&reward).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return tx.Model(&User{}).Where("id = ? AND invite_reward_status = ?", userId, InviteRewardStatusPending).
					Updates(map[string]any{"invite_reward_status": InviteRewardStatusInvalid, "first_model_call_at": firstCallAt}).Error
			}
			return err
		}
		claim := tx.Model(&AffiliateReward{}).Where("id = ? AND inviter_reward_granted = ?", reward.Id, false).
			Updates(map[string]any{"inviter_reward_granted": true, "inviter_reward_granted_at": firstCallAt})
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected == 0 {
			return nil
		}
		if reward.InviterQuota < 0 {
			return errors.New("invite reward quota cannot be negative")
		}
		result := tx.Model(&User{}).
			Where("id = ? AND aff_quota <= ? AND aff_history <= ?", inviter.Id, common.MaxWalletQuota-reward.InviterQuota, common.MaxWalletQuota-reward.InviterQuota).
			Updates(map[string]any{
				"aff_count":   gorm.Expr("aff_count + ?", 1),
				"aff_quota":   gorm.Expr("aff_quota + ?", reward.InviterQuota),
				"aff_history": gorm.Expr("aff_history + ?", reward.InviterQuota),
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrWalletQuotaLimitExceeded
		}
		state := tx.Model(&User{}).Where("id = ? AND invite_reward_status = ?", userId, InviteRewardStatusPending).
			Updates(map[string]any{"invite_reward_status": InviteRewardStatusRewarded, "first_model_call_at": firstCallAt})
		if state.Error != nil {
			return state.Error
		}
		if state.RowsAffected != 1 {
			return errors.New("invite reward state changed during activation")
		}
		inviterId, inviterQuota = inviter.Id, reward.InviterQuota
		return nil
	})
	return inviterId, inviterQuota, err
}
