package common

import "testing"

func TestSupportRolePermissions(t *testing.T) {
	if !IsValidateRole(RoleSupportUser) {
		t.Fatalf("support role should be valid")
	}
	if RoleSupportUser >= RoleAdminUser {
		t.Fatalf("support role must stay below admin role")
	}
	if !RoleHasPermission(RoleSupportUser, PermissionRedemptionRead) {
		t.Fatalf("support role should read redemption codes")
	}
	if !RoleHasPermission(RoleSupportUser, PermissionRedemptionDisable) {
		t.Fatalf("support role should disable redemption codes")
	}
	if !RoleHasPermission(RoleSupportUser, PermissionRedemptionDelete) {
		t.Fatalf("support role should delete redemption codes")
	}
	if RoleHasPermission(RoleSupportUser, PermissionRedemptionManage) {
		t.Fatalf("support role should not fully manage redemption codes")
	}
	if !RoleHasPermission(RoleSupportUser, PermissionUserQuotaDecrease) {
		t.Fatalf("support role should decrease ordinary user quota")
	}
	if !RoleHasPermission(RoleSupportUser, PermissionAgentDownlineTransfer) {
		t.Fatalf("support role should transfer agent downline users")
	}
	if !RoleHasPermission(RoleSupportUser, PermissionAgentBalanceAdjust) {
		t.Fatalf("support role should adjust agent rebate balance")
	}
	if !RoleHasPermission(RoleSupportUser, PermissionErrorLogRead) {
		t.Fatalf("support role should read error logs")
	}
	if !RoleHasPermission(RoleAdminUser, PermissionErrorLogRead) {
		t.Fatalf("admin role should read error logs")
	}
	if !RoleHasPermission(RoleRootUser, PermissionErrorLogRead) {
		t.Fatalf("root role should read error logs")
	}
	if !RoleHasPermission(RoleSupportUser, PermissionErrorLogHandle) {
		t.Fatalf("support role should handle error logs")
	}
	if !RoleHasPermission(RoleAdminUser, PermissionErrorLogHandle) {
		t.Fatalf("admin role should handle error logs")
	}
	if !RoleHasPermission(RoleRootUser, PermissionErrorLogHandle) {
		t.Fatalf("root role should handle error logs")
	}
	if RoleHasPermission(RoleCommonUser, PermissionErrorLogHandle) {
		t.Fatalf("common role should not handle error logs")
	}
	if RoleHasPermission(RoleGuestUser, PermissionErrorLogHandle) {
		t.Fatalf("guest role should not handle error logs")
	}
	if RoleHasPermission(RoleCommonUser, PermissionErrorLogRead) {
		t.Fatalf("common role should not read error logs")
	}
	if RoleHasPermission(RoleGuestUser, PermissionErrorLogRead) {
		t.Fatalf("guest role should not read error logs")
	}
	if RoleHasPermission(RoleSupportUser, "admin.full_access") {
		t.Fatalf("support role should not receive unknown permissions")
	}
}
