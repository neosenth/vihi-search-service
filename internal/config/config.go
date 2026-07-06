package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type ServerConfig struct {
	Port             string
	Host             string
	ShutdownTimeout  time.Duration
	EnableReflection bool
}

type RedisConfig struct {
	Mode             string
	Addr             string
	MasterName       string
	SentinelAddrs    []string
	Password         string
	SentinelPassword string
	DB               int
	KeyPrefix        string
}

type UserServiceConfig struct {
	URL     string
	Timeout time.Duration
}

type FeedServiceConfig struct {
	URL     string
	Timeout time.Duration
}

type InteractionServiceConfig struct {
	URL     string
	Timeout time.Duration
}

type CacheConfig struct {
	UserTTL    time.Duration
	VideoTTL   time.Duration
	HashtagTTL time.Duration
	Enabled    bool
}

type NATSConfig struct {
	Servers           []string
	AuthToken         string
	SubjectUserEvents string
}

type ServiceConfig struct {
	DefaultPageSize            int
	MaxPageSize                int
	MaxQueryLength             int
	DefaultLimit               int
	ServiceName                string              // Name of this service
	PublicEndpoints            map[string]bool     // No auth required
	InternalEndpoints          map[string]bool     // Service-to-service only RPCs
	AdminEndpoints             map[string][]string // Role-based access (procedure -> required roles)
	RateLimitEnabled           bool                // Rate limit Search and SearchAutocomplete
	RateLimitFailOpen          bool                // Allow traffic when limiter backend is unavailable
	TrustProxyHeaders          bool                // Trust gateway-provided proxy headers for rate limiting
	RateLimitKeyPrefix         string              // Redis key prefix for rate limit buckets
	SearchRateLimitRPM         int                 // Requests per minute for Search
	SearchRateLimitBurst       int                 // Burst size for Search
	AutocompleteRateLimitRPM   int                 // Requests per minute for SearchAutocomplete
	AutocompleteRateLimitBurst int                 // Burst size for SearchAutocomplete
}

type Config struct {
	Server             ServerConfig
	Redis              RedisConfig
	UserService        UserServiceConfig
	FeedService        FeedServiceConfig
	InteractionService InteractionServiceConfig
	Cache              CacheConfig
	NATS               NATSConfig
	Service            ServiceConfig
}

func Load() (*Config, error) {
	// Load .env file if it exists
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, relying on environment variables")
	}

	// Redis configuration
	redisMode := getEnv("REDIS_MODE", "standalone")
	redisAddr := getEnv("REDIS_ADDR", "localhost:6379")
	sentinelAddrsStr := getEnv("REDIS_SENTINEL_ADDRS", "")
	var sentinelAddrs []string
	if sentinelAddrsStr != "" {
		sentinelAddrs = strings.Split(sentinelAddrsStr, ",")
		for i, addr := range sentinelAddrs {
			sentinelAddrs[i] = strings.TrimSpace(addr)
		}
	}

	cfg := &Config{
		Server: ServerConfig{
			Port:             getEnv("PORT", "8005"),
			Host:             getEnv("HOST", "0.0.0.0"),
			ShutdownTimeout:  getEnvAsDuration("SHUTDOWN_TIMEOUT", 10*time.Second),
			EnableReflection: getEnvAsBool("ENABLE_REFLECTION", true),
		},
		Redis: RedisConfig{
			Mode:             redisMode,
			Addr:             redisAddr,
			SentinelAddrs:    sentinelAddrs,
			MasterName:       getEnv("REDIS_MASTER_NAME", "mymaster"),
			Password:         getEnv("REDIS_PASSWORD", ""),
			SentinelPassword: getEnv("REDIS_SENTINEL_PASSWORD", ""),
			DB:               getEnvAsInt("REDIS_DB", 0),
			KeyPrefix:        getEnv("REDIS_KEY_PREFIX", "search-service"),
		},
		UserService: UserServiceConfig{
			URL:     getEnv("USER_SERVICE_URL", "http://localhost:8001"),
			Timeout: getEnvAsDuration("USER_SERVICE_TIMEOUT", 5*time.Second),
		},
		FeedService: FeedServiceConfig{
			URL:     getEnv("FEED_SERVICE_URL", "http://localhost:8007"),
			Timeout: getEnvAsDuration("FEED_SERVICE_TIMEOUT", 10*time.Second),
		},
		InteractionService: InteractionServiceConfig{
			URL:     getEnv("INTERACTION_SERVICE_URL", "http://localhost:8003"),
			Timeout: getEnvAsDuration("INTERACTION_SERVICE_TIMEOUT", 5*time.Second),
		},
		Cache: CacheConfig{
			UserTTL:    getEnvAsDuration("CACHE_USER_TTL", 5*time.Minute),
			VideoTTL:   getEnvAsDuration("CACHE_VIDEO_TTL", 2*time.Minute),
			HashtagTTL: getEnvAsDuration("CACHE_HASHTAG_TTL", 10*time.Minute),
			Enabled:    getEnvAsBool("CACHE_ENABLED", true),
		},
		NATS: NATSConfig{
			Servers:           getEnvAsCSV("NATS_SERVERS", ""),
			AuthToken:         getEnv("NATS_AUTH_TOKEN", ""),
			SubjectUserEvents: getEnv("NATS_SUBJECT_USER_EVENTS", "vihi.user.events.v1"),
		},
		Service: ServiceConfig{
			DefaultPageSize: getEnvAsInt("DEFAULT_PAGE_SIZE", 20),
			MaxPageSize:     getEnvAsInt("MAX_PAGE_SIZE", 100),
			MaxQueryLength:  getEnvAsInt("MAX_QUERY_LENGTH", 100),
			DefaultLimit:    getEnvAsInt("DEFAULT_LIMIT", 20),
			ServiceName:     getEnv("SERVICE_NAME", "search-service"),
			PublicEndpoints: map[string]bool{}, // Search and SearchAutocomplete are protected (auth required)
			// GetPopularSearches feeds Discover's trending-searches rail via
			// feed-service's internal client (X-Service-Name only). It was never
			// registered here, so the call fell through to the protected path and
			// failed Unauthenticated — leaving the rail silently empty since feed
			// v0.0.58. No app/gateway caller uses this RPC.
			InternalEndpoints: map[string]bool{
				"/search.v1.SearchService/GetPopularSearches": true,
			},
			AdminEndpoints:             map[string][]string{},
			RateLimitEnabled:           getEnvAsBool("RATE_LIMIT_ENABLED", true),
			RateLimitFailOpen:          getEnvAsBool("RATE_LIMIT_FAIL_OPEN", true),
			TrustProxyHeaders:          getEnvAsBool("RATE_LIMIT_TRUST_PROXY_HEADERS", true),
			RateLimitKeyPrefix:         getEnv("RATE_LIMIT_KEY_PREFIX", "search-service:rate-limit"),
			SearchRateLimitRPM:         getEnvAsInt("SEARCH_RATE_LIMIT_RPM", getEnvAsInt("RATE_LIMIT_RPM", 60)),
			SearchRateLimitBurst:       getEnvAsInt("SEARCH_RATE_LIMIT_BURST", getEnvAsInt("RATE_LIMIT_BURST", 20)),
			AutocompleteRateLimitRPM:   getEnvAsInt("AUTOCOMPLETE_RATE_LIMIT_RPM", 120),
			AutocompleteRateLimitBurst: getEnvAsInt("AUTOCOMPLETE_RATE_LIMIT_BURST", 30),
		},
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func getEnvAsCSV(key, defaultValue string) []string {
	raw := strings.TrimSpace(getEnv(key, defaultValue))
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			values = append(values, part)
		}
	}
	return values
}

func (c *Config) GetServerAddr() string {
	return fmt.Sprintf("%s:%s", c.Server.Host, c.Server.Port)
}

func (c *Config) GetRedisAddr() string {
	return c.Redis.Addr
}

func (c *Config) Validate() error {
	if c.Service.RateLimitEnabled {
		if strings.TrimSpace(c.Service.RateLimitKeyPrefix) == "" {
			return fmt.Errorf("RATE_LIMIT_KEY_PREFIX is required when rate limiting is enabled")
		}
		if c.Service.SearchRateLimitRPM <= 0 || c.Service.SearchRateLimitBurst <= 0 {
			return fmt.Errorf("SEARCH_RATE_LIMIT_RPM and SEARCH_RATE_LIMIT_BURST must be > 0")
		}
		if c.Service.AutocompleteRateLimitRPM <= 0 || c.Service.AutocompleteRateLimitBurst <= 0 {
			return fmt.Errorf("AUTOCOMPLETE_RATE_LIMIT_RPM and AUTOCOMPLETE_RATE_LIMIT_BURST must be > 0")
		}
	}
	return nil
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

func getEnvAsInt(key string, defaultValue int) int {
	valStr := getEnv(key, "")
	if valStr == "" {
		return defaultValue
	}
	val, err := strconv.Atoi(valStr)
	if err != nil {
		return defaultValue
	}
	return val
}

func getEnvAsBool(key string, defaultValue bool) bool {
	valStr := getEnv(key, "")
	if valStr == "" {
		return defaultValue
	}
	val, err := strconv.ParseBool(valStr)
	if err != nil {
		return defaultValue
	}
	return val
}

func getEnvAsDuration(key string, defaultValue time.Duration) time.Duration {
	valStr := getEnv(key, "")
	if valStr == "" {
		return defaultValue
	}
	val, err := time.ParseDuration(valStr)
	if err != nil {
		return defaultValue
	}
	return val
}
