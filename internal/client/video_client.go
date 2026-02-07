package client

import (
	"context"
	"fmt"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	commonv1 "git.xsenth.com/neosenth/vihi-gen-go/common/v1"
	videov1 "git.xsenth.com/neosenth/vihi-gen-go/video/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/video/v1/videov1connect"

	"vihi-search-service/internal/middleware"
)

// VideoClient handles communication with the Video Service
type VideoClient struct {
	client videov1connect.VideoServiceClient
	config VideoClientConfig
}

// VideoClientConfig holds configuration for the video client
type VideoClientConfig struct {
	BaseURL string
	Timeout time.Duration
}

// VideoSearchResult represents a video search result
type VideoSearchResult struct {
	ID              uuid.UUID
	UserID          uuid.UUID
	Description     *string
	ThumbnailURL    *string
	ViewCount       int64
	LikeCount       int64
	CreatorUsername string
	CreatorAvatarURL *string
	PublishedAt     *time.Time
}

// HashtagSearchResult represents a hashtag search result
type HashtagSearchResult struct {
	ID       uuid.UUID
	Name     string
	UseCount int64
}

// NewVideoClient creates a new Video Service client
func NewVideoClient(cfg VideoClientConfig) *VideoClient {
	httpClient := newHTTP2Client(cfg.Timeout)

	client := videov1connect.NewVideoServiceClient(
		httpClient,
		cfg.BaseURL,
		connect.WithGRPC(),
	)

	return &VideoClient{
		client: client,
		config: cfg,
	}
}

// SearchVideos searches for videos by query.
// Forwards gateway auth headers when present for future compatibility with video-service.
func (c *VideoClient) SearchVideos(ctx context.Context, query string, limit, offset int) ([]*VideoSearchResult, int64, error) {
	req := connect.NewRequest(&videov1.SearchVideosRequest{
		Query: query,
		Pagination: &commonv1.PaginationRequest{
			Page:     int32((offset / limit) + 1),
			PageSize: int32(limit),
		},
	})
	if uid := middleware.GetUserIDFromContext(ctx); uid != "" {
		req.Header().Set(middleware.HeaderUserID, uid)
		req.Header().Set(middleware.HeaderAuthenticated, "true")
	}

	resp, err := c.client.SearchVideos(ctx, req)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to search videos: %w", err)
	}

	results := make([]*VideoSearchResult, 0, len(resp.Msg.Videos))
	for _, video := range resp.Msg.Videos {
		videoID, err := uuid.Parse(video.Id)
		if err != nil {
			continue
		}

		userID, err := uuid.Parse(video.UserId)
		if err != nil {
			continue
		}

		var description *string
		if video.Description != "" {
			description = &video.Description
		}

		var thumbnailURL *string
		if video.ThumbnailUrl != "" {
			thumbnailURL = &video.ThumbnailUrl
		}

		var publishedAt *time.Time
		if video.PublishedAt > 0 {
			t := time.Unix(video.PublishedAt, 0)
			publishedAt = &t
		}

		creatorUsername := ""
		creatorAvatarURL := ""
		if video.Creator != nil {
			creatorUsername = video.Creator.Username
			creatorAvatarURL = video.Creator.AvatarUrl
		}

		results = append(results, &VideoSearchResult{
			ID:              videoID,
			UserID:          userID,
			Description:     description,
			ThumbnailURL:    thumbnailURL,
			ViewCount:       video.ViewCount,
			LikeCount:       video.LikeCount,
			CreatorUsername: creatorUsername,
			CreatorAvatarURL: &creatorAvatarURL,
			PublishedAt:     publishedAt,
		})
	}

	total := int64(0)
	if resp.Msg.Pagination != nil {
		total = resp.Msg.Pagination.TotalItems
	}

	return results, total, nil
}

// SearchHashtags searches for hashtags by query.
// Forwards gateway auth headers when present for future compatibility with video-service.
func (c *VideoClient) SearchHashtags(ctx context.Context, query string, limit int) ([]*HashtagSearchResult, error) {
	req := connect.NewRequest(&videov1.SearchHashtagsRequest{
		Query: query,
		Limit: int32(limit),
	})
	if uid := middleware.GetUserIDFromContext(ctx); uid != "" {
		req.Header().Set(middleware.HeaderUserID, uid)
		req.Header().Set(middleware.HeaderAuthenticated, "true")
	}

	resp, err := c.client.SearchHashtags(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to search hashtags: %w", err)
	}

	results := make([]*HashtagSearchResult, 0, len(resp.Msg.Hashtags))
	for _, hashtag := range resp.Msg.Hashtags {
		hashtagID, err := uuid.Parse(hashtag.Id)
		if err != nil {
			continue
		}

		results = append(results, &HashtagSearchResult{
			ID:       hashtagID,
			Name:     hashtag.Name,
			UseCount: hashtag.UseCount,
		})
	}

	return results, nil
}
