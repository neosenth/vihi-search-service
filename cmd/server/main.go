package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"connectrpc.com/connect"
	"connectrpc.com/grpcreflect"
	"github.com/redis/go-redis/v9"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"

	"vihi-search-service/internal/aggregator"
	"vihi-search-service/internal/cache"
	"vihi-search-service/internal/client"
	"vihi-search-service/internal/config"
	"vihi-search-service/internal/handler"
	"vihi-search-service/internal/middleware"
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
	cfg := config.Load()

	logger.Info("Starting vihi-search-service",
		"port", cfg.Server.Port,
		"host", cfg.Server.Host,
	)

	// Initialize Redis client for caching
	var redisClient *redis.Client
	if cfg.Cache.Enabled {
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
			logger.Warn("Failed to connect to Redis, continuing without caching", "error", err)
			redisClient = nil // Disable caching if Redis is unavailable
		} else {
			logger.Info("Connected to Redis")
		}
	}

	// Initialize service clients
	userClient := client.NewUserClient(client.UserClientConfig{
		BaseURL: cfg.UserService.URL,
		Timeout: cfg.UserService.Timeout,
	})
	logger.Info("Initialized User Service client", "url", cfg.UserService.URL)

	videoClient := client.NewVideoClient(client.VideoClientConfig{
		BaseURL: cfg.VideoService.URL,
		Timeout: cfg.VideoService.Timeout,
	})
	logger.Info("Initialized Video Service client", "url", cfg.VideoService.URL)

	var feedClient *client.FeedClient
	if cfg.FeedService.URL != "" {
		feedClient = client.NewFeedClient(client.FeedClientConfig{
			BaseURL: cfg.FeedService.URL,
			Timeout: cfg.FeedService.Timeout,
		})
		logger.Info("Initialized Feed Service client (video/hashtag discovery)", "url", cfg.FeedService.URL)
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

	// Initialize fuzzy matcher
	fuzzyMatcher := service.NewFuzzyMatcher()
	logger.Info("Initialized fuzzy matcher")

	// Initialize personalizer with interaction client for enhanced personalization
	personalizer := service.NewPersonalizer(userClient, interactionClient)
	logger.Info("Initialized personalizer")

	// Initialize search service
	searchService := service.NewSearchService(
		userClient,
		videoClient,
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
		middleware.NewRateLimitInterceptor(cfg),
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

	// Ready check endpoint - verify dependencies (user-service, video-service, Redis when cache enabled)
	readyHTTPClient := &http.Client{Timeout: 2 * time.Second}
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		// Check user-service
		if resp, err := readyHTTPClient.Get(cfg.UserService.URL + "/health"); err != nil || resp == nil || resp.StatusCode != http.StatusOK {
			if resp != nil {
				resp.Body.Close()
			}
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("User service not ready"))
			return
		} else {
			resp.Body.Close()
		}
		// Check video-service
		if resp, err := readyHTTPClient.Get(cfg.VideoService.URL + "/health"); err != nil || resp == nil || resp.StatusCode != http.StatusOK {
			if resp != nil {
				resp.Body.Close()
			}
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("Video service not ready"))
			return
		} else {
			resp.Body.Close()
		}
		// Check feed-service when used for video/hashtag discovery
		if cfg.FeedService.URL != "" {
			if resp, err := readyHTTPClient.Get(cfg.FeedService.URL + "/health"); err != nil || resp == nil || resp.StatusCode != http.StatusOK {
				if resp != nil {
					resp.Body.Close()
				}
				w.WriteHeader(http.StatusServiceUnavailable)
				w.Write([]byte("Feed service not ready"))
				return
			} else {
				resp.Body.Close()
			}
		}
		// Check Redis when cache enabled
		if cfg.Cache.Enabled && redisClient != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := redisClient.Ping(ctx).Err(); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				w.Write([]byte("Redis not ready"))
				return
			}
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Ready"))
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
