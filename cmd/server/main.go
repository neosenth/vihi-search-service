package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"connectrpc.com/connect"
	"connectrpc.com/grpcreflect"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"

	"vihi-search-service/internal/accountdeletion"
	"vihi-search-service/internal/aggregator"
	"vihi-search-service/internal/cache"
	"vihi-search-service/internal/client"
	"vihi-search-service/internal/config"
	"vihi-search-service/internal/handler"
	"vihi-search-service/internal/middleware"
	"vihi-search-service/internal/observability"
	"vihi-search-service/internal/ratelimit"
	"vihi-search-service/internal/service"

	searchv1connect "git.xsenth.com/neosenth/vihi-gen-go/search/v1/searchv1connect"
)

func main() {
	// Initialize structured logger
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	logger.Info("Starting vihi-search-service",
		"port", cfg.Server.Port,
		"host", cfg.Server.Host,
	)

	// Initialize Redis client for caching
	var redisClient *redis.Client
	if cfg.Cache.Enabled || cfg.Service.RateLimitEnabled {
		if cfg.Redis.Mode == "sentinel" {
			// Sentinel mode
			failoverOpts := &redis.FailoverOptions{
				MasterName:    cfg.Redis.MasterName,
				SentinelAddrs: cfg.Redis.SentinelAddrs,
				Password:      cfg.Redis.Password,
				DB:            cfg.Redis.DB,
			}
			if cfg.Redis.SentinelPassword != "" {
				failoverOpts.SentinelPassword = cfg.Redis.SentinelPassword
			}
			redisClient = redis.NewFailoverClient(failoverOpts)
			logger.Info("Initialized Redis client in sentinel mode",
				"master", cfg.Redis.MasterName,
				"sentinels", cfg.Redis.SentinelAddrs)
		} else {
			// Standalone mode
			redisClient = redis.NewClient(&redis.Options{
				Addr:     cfg.GetRedisAddr(),
				Password: cfg.Redis.Password,
				DB:       cfg.Redis.DB,
			})
			logger.Info("Initialized Redis client in standalone mode", "addr", cfg.GetRedisAddr())
		}
		defer redisClient.Close()

		// Verify Redis connection
		if err := redisClient.Ping(context.Background()).Err(); err != nil {
			logger.Warn("Failed to connect to Redis, continuing in degraded mode", "error", err)
			observability.SetSoftDependencyHealthy("redis", false)
		} else {
			logger.Info("Connected to Redis")
			observability.SetSoftDependencyHealthy("redis", true)
		}
	}

	// Initialize service clients
	userClient := client.NewUserClient(client.UserClientConfig{
		BaseURL: cfg.UserService.URL,
		Timeout: cfg.UserService.Timeout,
	})
	logger.Info("Initialized User Service client", "url", cfg.UserService.URL)

	var feedClient *client.FeedClient
	if cfg.FeedService.URL != "" {
		feedClient = client.NewFeedClient(client.FeedClientConfig{
			BaseURL: cfg.FeedService.URL,
			Timeout: cfg.FeedService.Timeout,
		})
		logger.Info("Initialized Feed Service client (content/hashtag discovery)", "url", cfg.FeedService.URL)
	}

	// Initialize interaction service client for personalization
	interactionClient := client.NewInteractionClient(client.InteractionClientConfig{
		BaseURL:     cfg.InteractionService.URL,
		Timeout:     cfg.InteractionService.Timeout,
		ServiceName: cfg.Service.ServiceName,
	})
	logger.Info("Initialized Interaction Service client", "url", cfg.InteractionService.URL)

	// Initialize cache
	var searchCache *cache.RedisCache
	if cfg.Cache.Enabled && redisClient != nil {
		searchCache = cache.NewRedisCache(redisClient, cfg.Redis.KeyPrefix)
		logger.Info("Initialized search cache")
	}

	// Initialize aggregator with fuzzy similarity for typo-tolerant user ranking
	resultAggregator := aggregator.NewResultAggregator(service.CalculateSimilarity)

	// Initialize autocomplete service
	var autocompleteService *service.AutocompleteService
	if redisClient != nil {
		autocompleteService = service.NewAutocompleteService(redisClient, cfg.Redis.KeyPrefix)
		logger.Info("Initialized autocomplete service")
	}
	deletionWorkerCtx, deletionWorkerCancel := context.WithCancel(context.Background())
	defer deletionWorkerCancel()
	deletionWorker := accountdeletion.NewWorker(redisClient, cfg.Redis.KeyPrefix, cfg.NATS.Servers, cfg.NATS.AuthToken, cfg.NATS.SubjectUserEvents)
	if err := deletionWorker.Start(deletionWorkerCtx); err != nil {
		logger.Warn("Account deletion search cleanup worker disabled", "error", err)
	} else {
		defer deletionWorker.Stop()
		logger.Info("Account deletion search cleanup worker started")
	}

	// Initialize fuzzy matcher
	fuzzyMatcher := service.NewFuzzyMatcher()
	logger.Info("Initialized fuzzy matcher")

	// Initialize personalizer with interaction client for enhanced personalization
	personalizer := service.NewPersonalizer(userClient, interactionClient)
	logger.Info("Initialized personalizer")

	// Initialize search service
	searchService := service.NewSearchService(
		userClient,
		feedClient,
		resultAggregator,
		searchCache,
		autocompleteService,
		fuzzyMatcher,
		personalizer,
		cfg,
	)

	// Initialize handler
	searchHandler := handler.NewSearchHandler(searchService)

	// Create interceptors: auth first (injects user/ip), then rate limit (uses user/ip for key)
	interceptors := connect.WithInterceptors(
		middleware.NewAuthInterceptor(cfg),
		middleware.NewRateLimitInterceptor(cfg, ratelimit.NewRedisLimiter(redisClient, cfg.Service.RateLimitKeyPrefix)),
	)

	// Create HTTP mux
	mux := http.NewServeMux()

	// Register search service
	path, handler := searchv1connect.NewSearchServiceHandler(searchHandler, interceptors)
	mux.Handle(path, handler)

	// Register gRPC reflection if enabled
	if cfg.Server.EnableReflection {
		reflector := grpcreflect.NewStaticReflector(
			"search.v1.SearchService",
		)
		mux.Handle(grpcreflect.NewHandlerV1(reflector))
		mux.Handle(grpcreflect.NewHandlerV1Alpha(reflector))
		logger.Info("gRPC reflection enabled")
	}

	// Health check endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})
	mux.Handle("/metrics", promhttp.Handler())

	// Ready check endpoint - verify only local process dependencies.
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		checks := make([]readinessCheck, 0, 1)
		if cfg.Cache.Enabled || cfg.Service.RateLimitEnabled {
			checks = append(checks, softReadyCheck("redis", func() error {
				if redisClient == nil {
					observability.SetSoftDependencyHealthy("redis", false)
					return fmt.Errorf("redis unavailable; service is running in degraded mode")
				}
				ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
				defer cancel()
				if err := redisClient.Ping(ctx).Err(); err != nil {
					observability.SetSoftDependencyHealthy("redis", false)
					return err
				}
				observability.SetSoftDependencyHealthy("redis", true)
				return nil
			}))
		}
		writeReadiness(w, checks)
	})

	// Create HTTP server with h2c for HTTP/2 without TLS
	server := &http.Server{
		Addr:         cfg.GetServerAddr(),
		Handler:      h2c.NewHandler(mux, &http2.Server{}),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// Start server in goroutine
	go func() {
		logger.Info("Server listening", "addr", cfg.GetServerAddr())
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("Shutting down server...")

	// Graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logger.Error("Server forced to shutdown", "error", err)
	}

	logger.Info("Server stopped")
}

type readinessCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

type readinessResponse struct {
	Status string           `json:"status"`
	Checks []readinessCheck `json:"checks"`
}

func readyCheck(name string, fn func() error) readinessCheck {
	if err := fn(); err != nil {
		return readinessCheck{Name: name, Status: "fail", Detail: err.Error()}
	}
	return readinessCheck{Name: name, Status: "ok"}
}

func softReadyCheck(name string, fn func() error) readinessCheck {
	if err := fn(); err != nil {
		return readinessCheck{Name: name, Status: "degraded", Detail: err.Error()}
	}
	return readinessCheck{Name: name, Status: "ok"}
}

func checkHTTPDependency(ctx context.Context, baseURL string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/health", nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return nil
}

func writeReadiness(w http.ResponseWriter, checks []readinessCheck) {
	status := http.StatusOK
	body := readinessResponse{Status: "ok", Checks: checks}
	for _, check := range checks {
		if check.Status == "fail" {
			status = http.StatusServiceUnavailable
			body.Status = "fail"
			break
		}
		if check.Status == "degraded" && body.Status == "ok" {
			body.Status = "degraded"
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
