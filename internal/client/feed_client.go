package client

import (
	"context"
	"fmt"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	commonv1 "git.xsenth.com/neosenth/vihi-gen-go/common/v1"
	feedv1 "git.xsenth.com/neosenth/vihi-gen-go/feed/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/feed/v1/feedv1connect"

	"vihi-search-service/internal/middleware"
)

const feedServiceNameHeader = "X-Service-Name"
const feedServiceName = "search-service"

// FeedClient calls feed.v1.FeedService for video and hashtag discovery (returns FeedVideo-shaped data).
type FeedClient struct {
	client  feedv1connect.FeedServiceClient
	config  FeedClientConfig
}

// FeedClientConfig holds configuration for the feed client.
type FeedClientConfig struct {
	BaseURL string
	Timeout time.Duration
}

// NewFeedClient creates a new Feed Service client.
func NewFeedClient(cfg FeedClientConfig) *FeedClient {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}
	httpClient := newHTTP2Client(cfg.Timeout)
	client := feedv1connect.NewFeedServiceClient(httpClient, cfg.BaseURL, connect.WithGRPC())
	return &FeedClient{client: client, config: cfg}
}

// SearchVideos calls FeedService.SearchVideos and returns results as VideoSearchResult (FeedVideo-shaped).
func (c *FeedClient) SearchVideos(ctx context.Context, query string, limit, offset int) ([]*VideoSearchResult, int64, error) {
	page := 1
	if limit > 0 {
		page = offset/limit + 1
	}
	req := connect.NewRequest(&feedv1.SearchVideosRequest{
		Query: query,
		Pagination: &commonv1.PaginationRequest{
			Page:     int32(page),
			PageSize: int32(limit),
		},
	})
	req.Header().Set(feedServiceNameHeader, feedServiceName)
	if uid := middleware.GetUserIDFromContext(ctx); uid != "" {
		req.Header().Set(middleware.HeaderUserID, uid)
		req.Header().Set(middleware.HeaderAuthenticated, "true")
	}

	resp, err := c.client.SearchVideos(ctx, req)
	if err != nil {
		return nil, 0, fmt.Errorf("feed SearchVideos: %w", err)
	}

	results := make([]*VideoSearchResult, 0, len(resp.Msg.Videos))
	for _, v := range resp.Msg.Videos {
		vid, err := feedVideoToSearchResult(v)
		if err != nil {
			continue
		}
		results = append(results, vid)
	}

	total := resp.Msg.TotalCount
	if total == 0 {
		total = int64(len(results))
	}
	return results, total, nil
}

// SearchHashtags calls FeedService.SearchHashtags and returns results as HashtagSearchResult.
func (c *FeedClient) SearchHashtags(ctx context.Context, query string, limit int) ([]*HashtagSearchResult, error) {
	if limit <= 0 {
		limit = 20
	}
	req := connect.NewRequest(&feedv1.SearchHashtagsRequest{
		Query: query,
		Limit: int32(limit),
	})
	req.Header().Set(feedServiceNameHeader, feedServiceName)
	if uid := middleware.GetUserIDFromContext(ctx); uid != "" {
		req.Header().Set(middleware.HeaderUserID, uid)
		req.Header().Set(middleware.HeaderAuthenticated, "true")
	}

	resp, err := c.client.SearchHashtags(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("feed SearchHashtags: %w", err)
	}

	results := make([]*HashtagSearchResult, 0, len(resp.Msg.Hashtags))
	for _, h := range resp.Msg.Hashtags {
		hs, err := hashtagSummaryToSearchResult(h)
		if err != nil {
			continue
		}
		results = append(results, hs)
	}
	return results, nil
}

// feedVideoToSearchResult maps flattened FeedVideo (v0.0.60 schema: optional hls_url, thumbnail_url, caption, etc.) to VideoSearchResult.
func feedVideoToSearchResult(v *feedv1.FeedVideo) (*VideoSearchResult, error) {
	if v == nil || v.VideoId == "" {
		return nil, fmt.Errorf("empty feed video")
	}
	videoID, err := uuid.Parse(v.VideoId)
	if err != nil {
		return nil, err
	}
	creatorID, err := uuid.Parse(v.CreatorId)
	if err != nil {
		return nil, err
	}
	var creatorUsername, creatorAvatarURL string
	if v.Creator != nil {
		creatorUsername = v.Creator.Username
		creatorAvatarURL = v.Creator.AvatarUrl
	}
	var publishedAt *time.Time
	if v.PublishedAt > 0 {
		t := time.Unix(v.PublishedAt, 0)
		publishedAt = &t
	}
	var caption, thumbURL *string
	if v.Caption != nil && *v.Caption != "" {
		caption = v.Caption
	}
	if v.ThumbnailUrl != nil && *v.ThumbnailUrl != "" {
		thumbURL = v.ThumbnailUrl
	}
	return &VideoSearchResult{
		ID:               videoID,
		UserID:           creatorID,
		Caption:          caption,
		ThumbnailURL:     thumbURL,
		ViewCount:        v.ViewCount,
		LikeCount:        v.LikeCount,
		CommentCount:     v.CommentCount,
		ShareCount:       v.ShareCount,
		BookmarkCount:    v.BookmarkCount,
		IsLiked:          v.IsLiked,
		IsBookmarked:     v.IsBookmarked,
		CreatorUsername:  creatorUsername,
		CreatorAvatarURL: &creatorAvatarURL,
		PublishedAt:      publishedAt,
	}, nil
}

func hashtagSummaryToSearchResult(h *feedv1.HashtagSummary) (*HashtagSearchResult, error) {
	if h == nil || h.Id == "" {
		return nil, fmt.Errorf("empty hashtag summary")
	}
	id, err := uuid.Parse(h.Id)
	if err != nil {
		return nil, err
	}
	return &HashtagSearchResult{
		ID:       id,
		Name:     h.Name,
		UseCount: h.UseCount,
	}, nil
}
