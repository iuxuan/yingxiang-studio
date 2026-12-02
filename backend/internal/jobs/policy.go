package jobs

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// Policy governs per-user concurrency, global backlog shedding, daily quotas, and cost ceilings.
type Policy struct {
	MaxActivePerUser   int
	MaxGlobalQueue     int
	DailyLimitPerUser  int
	DailyBudgetFen     int
	PerJobArkCostFen   int
	RateLimitPerMinute int
}

func DefaultPolicy(providerMode string) Policy {
	dailyLimit := 20
	dailyBudget := 0
	if providerMode == "ark" {
		dailyLimit = 10
		dailyBudget = 120 // ¥1.20 default local dev safety cap
	}
	return Policy{
		MaxActivePerUser:   2,
		MaxGlobalQueue:     20,
		DailyLimitPerUser:  dailyLimit,
		DailyBudgetFen:     dailyBudget,
		PerJobArkCostFen:   12, // ¥0.12 estimated Flash output cost
		RateLimitPerMinute: 12,
	}
}

func PolicyFromEnv(providerMode string) Policy {
	p := DefaultPolicy(providerMode)
	p.MaxActivePerUser = envPositiveInt("JOB_MAX_ACTIVE_PER_USER", p.MaxActivePerUser)
	p.MaxGlobalQueue = envPositiveInt("JOB_MAX_GLOBAL_QUEUE", p.MaxGlobalQueue)
	p.DailyLimitPerUser = envPositiveInt("JOB_DAILY_LIMIT_PER_USER", p.DailyLimitPerUser)
	p.DailyBudgetFen = envNonNegativeInt("JOB_DAILY_BUDGET_FEN", p.DailyBudgetFen)
	p.PerJobArkCostFen = envPositiveInt("JOB_ARK_ESTIMATE_FEN", p.PerJobArkCostFen)
	p.RateLimitPerMinute = envPositiveInt("JOB_RATE_LIMIT_PER_MINUTE", p.RateLimitPerMinute)
	return p
}

func (p Policy) normalized(providerMode string) Policy {
	def := DefaultPolicy(providerMode)
	if p.MaxActivePerUser <= 0 {
		p.MaxActivePerUser = def.MaxActivePerUser
	}
	if p.MaxGlobalQueue <= 0 {
		p.MaxGlobalQueue = def.MaxGlobalQueue
	}
	if p.DailyLimitPerUser <= 0 {
		p.DailyLimitPerUser = def.DailyLimitPerUser
	}
	if p.PerJobArkCostFen <= 0 {
		p.PerJobArkCostFen = def.PerJobArkCostFen
	}
	if p.RateLimitPerMinute <= 0 {
		p.RateLimitPerMinute = def.RateLimitPerMinute
	}
	if p.DailyBudgetFen < 0 {
		p.DailyBudgetFen = def.DailyBudgetFen
	}
	return p
}

func (p Policy) EstimateFen(providerMode string) int {
	if providerMode == "ark" {
		return p.normalized(providerMode).PerJobArkCostFen
	}
	return 0
}

func envPositiveInt(name string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

func envNonNegativeInt(name string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		return fallback
	}
	return v
}

// RateLimiter checks per-user submission burst rate.
type RateLimiter interface {
	Allow(ctx context.Context, owner, providerMode string, limitPerMinute int) (bool, int, error)
	Close() error
}

// RedisRateLimiter enforces fixed-minute burst throttling via atomic Redis INCR + EXPIRE.
type RedisRateLimiter struct {
	client *redis.Client
	prefix string
}

var rateLimitScript = redis.NewScript(`
local current = redis.call("INCR", KEYS[1])
if current == 1 then
  redis.call("EXPIRE", KEYS[1], tonumber(ARGV[1]))
end
local ttl = redis.call("TTL", KEYS[1])
return {current, ttl}
`)

func NewRedisRateLimiter(ctx context.Context, addr, prefix string) (*RedisRateLimiter, error) {
	if strings.TrimSpace(prefix) == "" {
		prefix = "yingxiang:job:rl"
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	err := client.Ping(pingCtx).Err()
	cancel()
	if err != nil {
		_ = client.Close()
		return nil, err
	}
	return &RedisRateLimiter{client: client, prefix: prefix}, nil
}

func (r *RedisRateLimiter) Allow(ctx context.Context, owner, providerMode string, limitPerMinute int) (bool, int, error) {
	if r == nil || r.client == nil || limitPerMinute <= 0 {
		return true, 0, nil
	}
	bucket := time.Now().UTC().Format("200601021504")
	key := fmt.Sprintf("%s:%s:%s", r.prefix, owner, bucket)
	res, err := rateLimitScript.Run(ctx, r.client, []string{key}, 65).Int64Slice()
	if err != nil {
		// Fail closed for paid Ark calls when global quota Redis is down (per Go详细设计 §11.1).
		if providerMode == "ark" {
			return false, 5, ErrGlobalQuotaUnavailable
		}
		return true, 0, nil
	}
	count := int(res[0])
	ttl := int(res[1])
	if ttl <= 0 {
		ttl = 60
	}
	if count > limitPerMinute {
		return false, ttl, nil
	}
	return true, 0, nil
}

func (r *RedisRateLimiter) Close() error {
	if r == nil || r.client == nil {
		return nil
	}
	return r.client.Close()
}
