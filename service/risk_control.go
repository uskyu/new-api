package service

import "github.com/QuantumNous/new-api/model"

// RecordRiskIPOnLoginAsync records the client IP after a login has succeeded.
// Callers must pass an authenticated user ID and the client IP resolved by Gin.
func RecordRiskIPOnLoginAsync(userId int, ip string) {
	model.RecordRiskIPAsync(userId, 0, model.RiskIPSourceLogin, ip)
}

// RecordRiskIPOnTokenAuthAsync records the client IP after token authentication
// has succeeded. The token ID distinguishes independent credentials belonging
// to the same user.
func RecordRiskIPOnTokenAuthAsync(userId int, tokenId int, ip string) {
	model.RecordRiskIPAsync(userId, tokenId, model.RiskIPSourceToken, ip)
}
