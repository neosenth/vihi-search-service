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

type VideoServiceConfig struct {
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

type ServiceConfig struct {
	DefaultPageSize   int
	MaxPageSize       int
	MaxQueryLength    int
	DefaultLimit      int
	ServiceName       string              // Name of this service
	PublicEndpoints   map[string]bool     // No auth required
	InternalEndpoints map[string]bool     // Service-to-service only RPCs
	AdminEndpoints    map[string][]string // Role-based access (procedure -> required roles)
	RateLimitEnabled  bool                // Rate limit Search and SearchAutocomplete
	RateLimitRPM      int                 // Requests per minute per user/IP (default 60)
	RateLimitBurst    int                 // Burst size (default 20)
}

type Config struct {
	Server             ServerConfig
	Redis              RedisConfig
	UserService        UserServiceConfig
	VideoService       VideoServiceConfig
	FeedService        FeedServiceConfig
	InteractionService InteractionServiceConfig
	Cache              CacheConfig
	Service            ServiceConfig
}

func Load() *Config {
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
		VideoService: VideoServiceConfig{
			URL:     getEnv("VIDEO_SERVICE_URL", "http://localhost:8002"),
			Timeout: getEnvAsDuration("VIDEO_SERVICE_TIMEOUT", 5*time.Second),
		},
		FeedService: FeedServiceConfig{
			URL:     getEnv("FEED_SERVICE_URL", "http://localhost:8080"),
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
		Service: ServiceConfig{
			DefaultPageSize:   getEnvAsInt("DEFAULT_PAGE_SIZE", 20),
			MaxPageSize:       getEnvAsInt("MAX_PAGE_SIZE", 100),
			MaxQueryLength:    getEnvAsInt("MAX_QUERY_LENGTH", 100),
			DefaultLimit:      getEnvAsInt("DEFAULT_LIMIT", 20),
			ServiceName:       getEnv("SERVICE_NAME", "search-service"),
			PublicEndpoints:   map[string]bool{}, // Search and SearchAutocomplete are protected (auth required)
			InternalEndpoints: make(map[string]bool),
			AdminEndpoints:    map[string][]string{},
			RateLimitEnabled:  getEnvAsBool("RATE_LIMIT_ENABLED", true),
			RateLimitRPM:      getEnvAsInt("RATE_LIMIT_RPM", 60),
			RateLimitBurst:    getEnvAsInt("RATE_LIMIT_BURST", 20),
		},
	}

	return cfg
}

func (c *Config) GetServerAddr() string {
	return fmt.Sprintf("%s:%s", c.Server.Host, c.Server.Port)
}

func (c *Config) GetRedisAddr() string {
	return c.Redis.Addr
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
