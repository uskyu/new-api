package model

import (
	"fmt"
	"net"
	"strings"

	"github.com/QuantumNous/new-api/common"

	"github.com/bytedance/gopkg/util/gopool"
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

// recordUserIPChange updates the user's last IP and records the new
// (user, IP) pair. It returns false without writing when the current IP is
// empty, invalid, or unchanged from the previous IP.
func recordUserIPChange(userId int, previousIP, currentIP string) (bool, error) {
	current := NormalizeIPAddress(currentIP)
	if current == "" {
		return false, nil
	}
	if current == NormalizeIPAddress(previousIP) {
		return false, nil
	}

	now := common.GetTimestamp()
	result := DB.Model(&User{}).Where("id = ?", userId).Updates(map[string]any{
		"last_ip":    current,
		"last_ip_at": now,
	})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, nil
	}

	if err := DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}, {Name: "ip"}},
		DoUpdates: clause.Assignments(map[string]any{
			"last_seen_at": now,
		}),
	}).Create(&UserIPRecord{
		UserId:      userId,
		Ip:          current,
		FirstSeenAt: now,
		LastSeenAt:  now,
	}).Error; err != nil {
		return false, err
	}

	if err := invalidateUserCache(userId); err != nil {
		common.SysError(fmt.Sprintf("failed to invalidate user cache for user %d: %v", userId, err))
	}
	return true, nil
}

// RecordUserIPChangeAsync records an IP change in the background.
func RecordUserIPChangeAsync(userId int, previousIP, currentIP string) {
	gopool.Go(func() {
		if _, err := recordUserIPChange(userId, previousIP, currentIP); err != nil {
			common.SysError(fmt.Sprintf("failed to record user IP change for user %d: %v", userId, err))
		}
	})
}
