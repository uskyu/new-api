package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

// SQLite 在运行期只允许一个连接；完成订阅订单的事务内不能再通过全局 DB
// 查询套餐，否则会等待自己持有的唯一连接而死锁。此用例固定该回归。
func TestCompleteSubscriptionOrderWithSingleSQLiteConnection(t *testing.T) {
	truncateTables(t)

	user := User{
		Username: "subscription-sqlite-user",
		Password: "test-password",
		Group:    "default",
		Status:   common.UserStatusEnabled,
	}
	require.NoError(t, DB.Create(&user).Error)

	plan := SubscriptionPlan{
		Title:         "SQLite 订阅",
		PriceAmount:   1,
		Currency:      "USD",
		DurationUnit:  SubscriptionDurationMonth,
		DurationValue: 1,
		Enabled:       true,
		TotalAmount:   1000,
	}
	require.NoError(t, DB.Create(&plan).Error)

	order := SubscriptionOrder{
		UserId:          user.Id,
		PlanId:          plan.Id,
		Money:           1,
		TradeNo:         "SUB-SQLITE-SINGLE-CONN",
		PaymentMethod:   "alipay",
		PaymentChannel:  "B",
		PaymentProvider: PaymentProviderEpay,
		Status:          common.TopUpStatusPending,
		CreateTime:      common.GetTimestamp(),
	}
	require.NoError(t, DB.Create(&order).Error)

	done := make(chan error, 1)
	go func() {
		done <- CompleteSubscriptionOrder(order.TradeNo, `{"trade_status":"TRADE_SUCCESS"}`, PaymentProviderEpay, "alipay")
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("CompleteSubscriptionOrder deadlocked with a single SQLite connection")
	}

	var completed SubscriptionOrder
	require.NoError(t, DB.First(&completed, order.Id).Error)
	require.Equal(t, common.TopUpStatusSuccess, completed.Status)

	var topUp TopUp
	require.NoError(t, DB.Where("trade_no = ?", order.TradeNo).First(&topUp).Error)
	require.Equal(t, "B", topUp.PaymentChannel)
}
