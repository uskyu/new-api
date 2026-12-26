package service

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/require"
)

// A pipe with a minimal RESP exchange, not a local or shared Redis server.
func TestRiskCacheGenerationSwitch(t *testing.T) {
	previous, enabled := common.RDB, common.RedisEnabled
	until := riskRedisBypassUntil.Swap(0)
	t.Cleanup(func() {
		common.RDB, common.RedisEnabled = previous, enabled
		riskRedisBypassUntil.Store(until)
	})
	client, server := net.Pipe()
	defer server.Close()
	common.RedisEnabled = true
	common.RDB = redis.NewClient(&redis.Options{MaxRetries: -1, Dialer: func(context.Context, string, string) (net.Conn, error) { return client, nil }})
	defer common.RDB.Close()
	commands := make(chan string, 5)
	go func() {
		defer close(commands)
		r := bufio.NewReader(server)
		for _, reply := range []string{"$-1\r\n", "+OK\r\n", "$4\r\nnext\r\n"} {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "*")))
			if err != nil {
				return
			}
			var args []string
			for range n {
				if _, err := r.ReadString('\n'); err != nil {
					return
				}
				arg, err := r.ReadString('\n')
				if err != nil {
					return
				}
				args = append(args, strings.TrimSpace(arg))
			}
			if len(args) < 2 {
				return
			}
			commands <- fmt.Sprint(args[:2])
			if _, err := io.WriteString(server, reply); err != nil {
				return
			}
		}
	}()
	before, ok := riskVersionedKey("overview")
	require.True(t, ok)
	InvalidateRiskControlCache()
	after, ok := riskVersionedKey("overview")
	require.True(t, ok)
	require.NotEqual(t, before, after)
	for _, cmd := range []string{"get", "set", "get"} {
		require.Equal(t, "["+cmd+" "+riskRedisGeneration+"]", <-commands)
	}
	_ = common.RDB.Close()
	common.RDB = redis.NewClient(&redis.Options{MaxRetries: -1, Dialer: func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("offline") }})
	defer common.RDB.Close()
	InvalidateRiskControlCache()
	_, ok = riskVersionedKey("overview")
	require.False(t, ok, "do not reuse old pages after an unsuccessful generation switch")
}
