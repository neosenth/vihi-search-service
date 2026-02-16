package middleware

import (
	"context"
	"errors"
	"sync"

	"connectrpc.com/connect"

	"golang.org/x/time/rate"

	"vihi-search-service/internal/config"
)

var ErrRateLimitExceeded = errors.New("rate limit exceeded")

// Procedures that are rate limited (Search and SearchAutocomplete)
const (
	ProcedureSearch             = "/search.v1.SearchService/Search"
	ProcedureSearchAutocomplete = "/search.v1.SearchService/SearchAutocomplete"
)

// rateLimitKey returns a key for rate limiting: user ID when authenticated, else client IP.
func rateLimitKey(ctx context.Context, req connect.AnyRequest) string {
	if uid := GetUserIDFromContext(ctx); uid != "" {
		return "u:" + uid
	}
	if ip := req.Header().Get(HeaderClientIP); ip != "" {
		return "ip:" + ip
	}
	// Fallback: use Forwarded/X-Forwarded-For if set by gateway/proxy
	if fwd := req.Header().Get("X-Forwarded-For"); fwd != "" {
		return "ip:" + fwd
	}
	return "ip:unknown"
}

// limiters holds per-key rate limiters (lazy creation with mutex).
type limiters struct {
	mu       sync.Mutex
	limiters map[string]*rate.Limiter
	limit    rate.Limit
	burst    int
}

func (l *limiters) get(key string) *rate.Limiter {
	l.mu.Lock()
	defer l.mu.Unlock()
	lim, ok := l.limiters[key]
	if !ok {
		lim = rate.NewLimiter(l.limit, l.burst)
		l.limiters[key] = lim
	}
	return lim
}

// NewRateLimitInterceptor returns an interceptor that rate limits Search and SearchAutocomplete.
// Uses per-user ID when authenticated, else per client IP. Config: RateLimitRPM and RateLimitBurst.
func NewRateLimitInterceptor(cfg *config.Config) connect.UnaryInterceptorFunc {
	if cfg == nil || !cfg.Service.RateLimitEnabled {
		return func(next connect.UnaryFunc) connect.UnaryFunc {
			return next
		}
	}
	rpm := cfg.Service.RateLimitRPM
	if rpm < 1 {
		rpm = 60
	}
	burst := cfg.Service.RateLimitBurst
	if burst < 1 {
		burst = 20
	}
	// rate.Limit is per second; rpm/60 = per second
	lim := rate.Limit(float64(rpm) / 60.0)
	lm := &limiters{
		limiters: make(map[string]*rate.Limiter),
		limit:    lim,
		burst:    burst,
	}
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			procedure := req.Spec().Procedure
			if procedure != ProcedureSearch && procedure != ProcedureSearchAutocomplete {
				return next(ctx, req)
			}
			key := rateLimitKey(ctx, req)
			if !lm.get(key).Allow() {
				return nil, connect.NewError(connect.CodeResourceExhausted, ErrRateLimitExceeded)
			}
			return next(ctx, req)
		}
	}
}
