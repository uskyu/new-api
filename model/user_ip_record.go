package model

import (
	"fmt"
	"net"
	"strings"

	"github.com/QuantumNous/new-api/common"

	"github.com/bytedance/gopkg/util/gopool"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// UserIPRecord stores one row per (user, IP) pair seen by the gateway.
type UserIPRecord struct {
	Id          int    `json:"id"`
	UserId      int    `json:"user_id" gorm:"uniqueIndex:uidx_user_ip_record,priority:1;index:idx_user_ip_record_ip_user,priority:2"`
	Ip          string `json:"ip" gorm:"type:varchar(64);uniqueIndex:uidx_user_ip_record,priority:2;index:idx_user_ip_record_ip_user,priority:1"`
	FirstSeenAt int64  `json:"first_seen_at" gorm:"type:bigint;default:0"`
	LastSeenAt  int64  `json:"last_seen_at" gorm:"type:bigint;default:0;index"`
}

func (UserIPRecord) TableName() string {
	return "user_ip_records"
}

// NormalizeIPAddress returns the canonical textual form of an IP address.
// IPv4-mapped IPv6 addresses are reduced to IPv4. Invalid input returns "".
func NormalizeIPAddress(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	ip := net.ParseIP(raw)
	if ip == nil {
		return ""
	}
	if ipv4 := ip.To4(); ipv4 != nil {
		return ipv4.String()
	}
	return ip.String()
}

// Check before scheduling a worker; the common case needs no parsing or SQL.
func changedUserIP(previousIP, currentIP string) string {
	if currentIP == previousIP {
		return ""
	}
	current := NormalizeIPAddress(currentIP)
	if current == "" || current == NormalizeIPAddress(previousIP) {
		return ""
	}
	return current
}

func recordUserIPChange(userId int, previousIP, currentIP string) (bool, error) {
	return persistUserIPChange(userId, changedUserIP(previousIP, currentIP))
}

func persistUserIPChange(userId int, current string) (bool, error) {
	if current == "" || userId <= 0 {
		return false, nil
	}
	changed := false
	err := DB.Transaction(func(tx *gorm.DB) error {
		// Concurrent requests can have the same stale cached IP. Only the
		// first transition should update history and invalidate the cache.
		now := common.GetTimestamp()
		result := tx.Model(&User{}).Where("id = ? AND (last_ip IS NULL OR last_ip <> ?)", userId, current).
			Updates(map[string]any{"last_ip": current, "last_ip_at": now})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		changed = true
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}, {Name: "ip"}},
			DoUpdates: clause.Assignments(map[string]any{"last_seen_at": now}),
		}).Create(&UserIPRecord{
			UserId: userId, Ip: current, FirstSeenAt: now, LastSeenAt: now,
		}).Error
	})
	if err != nil || !changed {
		return false, err
	}
	if err := invalidateUserCache(userId); err != nil {
		common.SysError(fmt.Sprintf("failed to invalidate user cache for user %d: %v", userId, err))
	}
	return true, nil
}

// RecordUserIPChangeAsync records an IP change in the background.
func RecordUserIPChangeAsync(userId int, previousIP, currentIP string) {
	current := changedUserIP(previousIP, currentIP)
	if current == "" || userId <= 0 {
		return
	}
	gopool.Go(func() {
		if _, err := persistUserIPChange(userId, current); err != nil {
			common.SysError(fmt.Sprintf("failed to record user IP change for user %d: %v", userId, err))
		}
	})
}
