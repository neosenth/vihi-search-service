package service

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"vihi-search-service/internal/aggregator"
	"vihi-search-service/internal/cache"
	"vihi-search-service/internal/client"
	"vihi-search-service/internal/config"
	"vihi-search-service/internal/middleware"
	"vihi-search-service/pkg/errutil"

	commonv1 "git.xsenth.com/neosenth/vihi-gen-go/common/v1"
	searchv1 "git.xsenth.com/neosenth/vihi-gen-go/search/v1"
)

// SearchService handles unified search across users, videos, and hashtags.
// When feedClient is set, video and hashtag results come from FeedService (FeedVideo-shaped).
type SearchService struct {
	userClient   *client.UserClient
	videoClient  *client.VideoClient
	feedClient   *client.FeedClient
	aggregator   *aggregator.ResultAggregator
	cache        *cache.RedisCache
	autocomplete *AutocompleteService
	fuzzyMatcher *FuzzyMatcher
	personalizer *Personalizer
	config       *config.Config
}

// NewSearchService creates a new search service.
// Pass a non-nil feedClient to use FeedService for video/hashtag (FeedVideo-shaped results).
func NewSearchService(
	userClient *client.UserClient,
	videoClient *client.VideoClient,
	feedClient *client.FeedClient,
	aggregator *aggregator.ResultAggregator,
	cache *cache.RedisCache,
	autocomplete *AutocompleteService,
	fuzzyMatcher *FuzzyMatcher,
	personalizer *Personalizer,
	cfg *config.Config,
) *SearchService {
	return &SearchService{
		userClient:   userClient,
		videoClient:  videoClient,
		feedClient:   feedClient,
		aggregator:   aggregator,
		cache:        cache,
		autocomplete: autocomplete,
		fuzzyMatcher: fuzzyMatcher,
		personalizer: personalizer,
		config:       cfg,
	}
}

// Search performs unified search across all entity types
func (s *SearchService) Search(
	ctx context.Context,
	req *searchv1.SearchRequest,
) (*searchv1.SearchResponse, error) {
	// Validate query
	query := req.Query
	if len(query) == 0 {
		return nil, errutil.ErrSearchQueryEmpty
	}
	if len(query) > s.config.Service.MaxQueryLength {
		return nil, errutil.ErrSearchQueryTooLong
	}

	// Normalize query
	query = normalizeQuery(query)

	// Apply fuzzy matching if enabled (handle typos)
	if s.fuzzyMatcher != nil {
		query = s.fuzzyMatcher.CorrectQuery(query)
	}

	// Record search for autocomplete and analytics (async, don't block; short timeout to avoid lingering goroutines)
	if s.autocomplete != nil {
		go func() {
			recordCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = s.autocomplete.RecordSearch(recordCtx, query)
		}()
	}

	// Determine what to search
	types := req.Types
	searchUsers := len(types) == 0 || containsType(types, searchv1.SearchType_SEARCH_TYPE_USERS)
	searchVideos := len(types) == 0 || containsType(types, searchv1.SearchType_SEARCH_TYPE_VIDEOS)
	searchHashtags := len(types) == 0 || containsType(types, searchv1.SearchType_SEARCH_TYPE_HASHTAGS)

	// Check cache if enabled; skip cache for authenticated users so personalization is always applied
	if s.config.Cache.Enabled && s.cache != nil && middleware.GetUserIDFromContext(ctx) == "" {
		if cached, err := s.cache.GetSearchResults(ctx, query, types); err == nil && cached != nil {
			return cached, nil
		}
	}

	// Calculate pagination
	pageSize := int(s.config.Service.DefaultPageSize)
	if req.Pagination != nil && req.Pagination.PageSize > 0 {
		pageSize = int(req.Pagination.PageSize)
		if pageSize > s.config.Service.MaxPageSize {
			pageSize = s.config.Service.MaxPageSize
		}
	}

	page := 1
	if req.Pagination != nil && req.Pagination.Page > 0 {
		page = int(req.Pagination.Page)
	}
	offset := (page - 1) * pageSize

	// Limit per service (fetch more than needed for better ranking)
	limitPerService := pageSize * 2 // Fetch 2x for better ranking

	// Parallel execution
	var wg sync.WaitGroup
	var userResults []*client.UserSearchResult
	var videoResults []*client.VideoSearchResult
	var hashtagResults []*client.HashtagSearchResult
	var userErr, videoErr, hashtagErr error

	if searchUsers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			userResults, _, userErr = s.userClient.SearchUsers(ctx, query, limitPerService, 0)
		}()
	}

	if searchVideos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.feedClient != nil {
				videoResults, _, videoErr = s.feedClient.SearchVideos(ctx, query, limitPerService, 0)
			} else {
				videoResults = []*client.VideoSearchResult{}
				// Video/hashtag discovery moved to FeedService; set FEED_SERVICE_URL for video/hashtag search
			}
		}()
	}

	if searchHashtags {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.feedClient != nil {
				hashtagResults, hashtagErr = s.feedClient.SearchHashtags(ctx, query, limitPerService)
			} else {
				hashtagResults = []*client.HashtagSearchResult{}
				// Hashtag discovery moved to FeedService; set FEED_SERVICE_URL for hashtag search
			}
		}()
	}

	wg.Wait()

	// Handle errors (log but don't fail the whole request)
	if userErr != nil {
		slog.Warn("user search upstream failed", "error", userErr, "query", query)
		userResults = []*client.UserSearchResult{}
	}
	if videoErr != nil {
		slog.Warn("video search upstream failed", "error", videoErr, "query", query)
		videoResults = []*client.VideoSearchResult{}
	}
	if hashtagErr != nil {
		slog.Warn("hashtag search upstream failed", "error", hashtagErr, "query", query)
		hashtagResults = []*client.HashtagSearchResult{}
	}

	// Aggregate and rank results
	allResults := s.aggregator.AggregateAndRank(query, userResults, videoResults, hashtagResults)

	// Apply personalization if user is authenticated
	// Get user ID from context (set by auth middleware; use middleware helper for correct key)
	if s.personalizer != nil {
		if userIDStr := middleware.GetUserIDFromContext(ctx); userIDStr != "" {
			allResults = s.personalizer.PersonalizeResults(ctx, userIDStr, allResults, query)
		}
	}

	// Apply pagination to ranked results
	totalResults := int64(len(allResults))
	start := offset
	end := offset + pageSize
	if start > len(allResults) {
		start = len(allResults)
	}
	if end > len(allResults) {
		end = len(allResults)
	}

	var paginatedResults []*searchv1.SearchResult
	if start < end {
		paginatedResults = allResults[start:end]
	} else {
		paginatedResults = []*searchv1.SearchResult{}
	}

	// Count by type
	var totalUsers, totalVideos, totalHashtags int64
	for _, result := range allResults {
		switch result.Type {
		case searchv1.SearchType_SEARCH_TYPE_USERS:
			totalUsers++
		case searchv1.SearchType_SEARCH_TYPE_VIDEOS:
			totalVideos++
		case searchv1.SearchType_SEARCH_TYPE_HASHTAGS:
			totalHashtags++
		}
	}

	// Build response
	response := &searchv1.SearchResponse{
		Results: paginatedResults,
		Summary: &searchv1.SearchSummary{
			TotalUsers:    totalUsers,
			TotalVideos:   totalVideos,
			TotalHashtags: totalHashtags,
			TotalResults:  totalResults,
		},
		Pagination: &commonv1.PaginationResponse{
			Page:        int32(page),
			PageSize:    int32(pageSize),
			TotalItems:  totalResults,
			TotalPages:  int32((totalResults + int64(pageSize) - 1) / int64(pageSize)),
			HasNext:     end < len(allResults),
			HasPrevious: page > 1,
		},
	}

	// Cache results if enabled (do not cache for authenticated users; do not cache empty results)
	if s.config.Cache.Enabled && s.cache != nil && middleware.GetUserIDFromContext(ctx) == "" && totalResults > 0 {
		// Determine TTL based on result type
		ttl := s.config.Cache.UserTTL
		if searchVideos {
			ttl = s.config.Cache.VideoTTL
		} else if searchHashtags {
			ttl = s.config.Cache.HashtagTTL
		}

		if err := s.cache.SetSearchResults(ctx, query, types, response, ttl); err != nil {
			slog.Warn("failed to cache search results", "error", err, "query", query)
		}
	}

	return response, nil
}

// SearchAutocomplete provides autocomplete suggestions
func (s *SearchService) SearchAutocomplete(
	ctx context.Context,
	req *searchv1.SearchAutocompleteRequest,
) (*searchv1.SearchAutocompleteResponse, error) {
	query := req.Query
	limit := int(req.Limit)
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}

	if s.autocomplete == nil {
		return &searchv1.SearchAutocompleteResponse{
			Suggestions: []string{},
		}, nil
	}

	suggestions, err := s.autocomplete.GetSuggestions(ctx, query, limit)
	if err != nil {
		slog.Warn("autocomplete failed", "error", err, "query", query)
		return &searchv1.SearchAutocompleteResponse{
			Suggestions: []string{},
		}, nil
	}

	return &searchv1.SearchAutocompleteResponse{
		Suggestions: suggestions,
	}, nil
}

// Helper functions

func normalizeQuery(query string) string {
	// Trim whitespace
	query = strings.TrimSpace(query)
	// Remove multiple spaces
	query = strings.Join(strings.Fields(query), " ")
	return query
}

func containsType(types []searchv1.SearchType, target searchv1.SearchType) bool {
	for _, t := range types {
		if t == target {
			return true
		}
	}
	return false
}
