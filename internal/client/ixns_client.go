package client

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"connectrpc.com/connect"

	commonv1 "git.xsenth.com/neosenth/vihi-gen-go/common/v1"
	ixnsv1 "git.xsenth.com/neosenth/vihi-gen-go/ixns/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/ixns/v1/ixnsv1connect"

	"vihi-search-service/internal/middleware"
)

// IxnsClient handles communication with the Interactions Service
type IxnsClient struct {
	client         ixnsv1connect.InteractionsServiceClient
	internalClient ixnsv1connect.InternalInteractionsServiceClient
	config         IxnsClientConfig
	serviceName    string // Name of this service for service-to-service calls
}

// IxnsClientConfig holds configuration for the ixns client
type IxnsClientConfig struct {
	BaseURL    string
	Timeout    time.Duration
	ServiceName string // Name of this service
}

// UserEngagementProfile represents user engagement data for personalization
type UserEngagementProfile struct {
	PreferredHashtags   []string
	PreferredSounds     []string
	PreferredCreators   []string
	ContentPreferences  []ContentPreference
}

// ContentPreference represents a content category preference
type ContentPreference struct {
	Category      string
	AffinityScore float64
}

// NewIxnsClient creates a new Interactions Service client
func NewIxnsClient(cfg IxnsClientConfig) *IxnsClient {
	httpClient := &http.Client{
		Timeout: cfg.Timeout,
	}

	client := ixnsv1connect.NewInteractionsServiceClient(
		httpClient,
		cfg.BaseURL,
		connect.WithGRPC(),
	)
	internalClient := ixnsv1connect.NewInternalInteractionsServiceClient(
		httpClient,
		cfg.BaseURL,
		connect.WithGRPC(),
	)

	return &IxnsClient{
		client:         client,
		internalClient: internalClient,
		config:         cfg,
		serviceName:    cfg.ServiceName,
	}
}

// GetUserEngagementProfile retrieves user engagement profile for personalization (internal endpoint)
func (c *IxnsClient) GetUserEngagementProfile(ctx context.Context, userID string) (*UserEngagementProfile, error) {
	req := connect.NewRequest(&ixnsv1.GetUserEngagementProfileRequest{
		UserId: userID,
	})

	// Add service header for internal endpoint access
	req.Header().Set("X-Service-Name", c.serviceName)

	resp, err := c.internalClient.GetUserEngagementProfile(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get user engagement profile: %w", err)
	}

	contentPrefs := make([]ContentPreference, 0, len(resp.Msg.ContentPreferences))
	for _, cp := range resp.Msg.ContentPreferences {
		contentPrefs = append(contentPrefs, ContentPreference{
			Category:      cp.Category,
			AffinityScore: float64(cp.AffinityScore), // Convert float32 to float64
		})
	}

	profile := &UserEngagementProfile{
		PreferredHashtags:  resp.Msg.PreferredHashtags,
		PreferredSounds:   resp.Msg.PreferredSounds,
		PreferredCreators: resp.Msg.PreferredCreators,
		ContentPreferences: contentPrefs,
	}

	return profile, nil
}

// GetUserLikes retrieves video IDs that the user has liked.
// Forwards gateway auth headers when caller is authenticated so ixns-service accepts the request.
func (c *IxnsClient) GetUserLikes(ctx context.Context, userID string, limit int) ([]string, error) {
	req := connect.NewRequest(&ixnsv1.GetUserLikesRequest{
		UserId: userID,
		Pagination: &commonv1.PaginationRequest{
			Page:     1,
			PageSize: int32(limit),
		},
	})

	if uid := middleware.GetUserIDFromContext(ctx); uid != "" {
		req.Header().Set(middleware.HeaderUserID, uid)
		req.Header().Set(middleware.HeaderAuthenticated, "true")
	}

	resp, err := c.client.GetUserLikes(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get user likes: %w", err)
	}

	videoIDs := make([]string, 0, len(resp.Msg.Videos))
	for _, video := range resp.Msg.Videos {
		videoIDs = append(videoIDs, video.VideoId)
	}

	return videoIDs, nil
}

// GetUserBookmarks retrieves video IDs that the user has bookmarked.
// Ixns-service resolves user from context only; we must forward gateway auth headers.
func (c *IxnsClient) GetUserBookmarks(ctx context.Context, userID string, limit int) ([]string, error) {
	req := connect.NewRequest(&ixnsv1.GetUserBookmarksRequest{
		Pagination: &commonv1.PaginationRequest{
			Page:     1,
			PageSize: int32(limit),
		},
	})

	if uid := middleware.GetUserIDFromContext(ctx); uid != "" {
		req.Header().Set(middleware.HeaderUserID, uid)
		req.Header().Set(middleware.HeaderAuthenticated, "true")
	}

	resp, err := c.client.GetUserBookmarks(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get user bookmarks: %w", err)
	}

	videoIDs := make([]string, 0, len(resp.Msg.Videos))
	for _, video := range resp.Msg.Videos {
		videoIDs = append(videoIDs, video.VideoId)
	}

	return videoIDs, nil
}

// BatchGetVideoInteractionStates retrieves interaction states for multiple videos (internal endpoint)
func (c *IxnsClient) BatchGetVideoInteractionStates(ctx context.Context, userID string, videoIDs []string) (map[string]*VideoInteractionState, error) {
	if len(videoIDs) == 0 {
		return make(map[string]*VideoInteractionState), nil
	}

	req := connect.NewRequest(&ixnsv1.BatchGetVideoInteractionStatesRequest{
		VideoIds: videoIDs,
	})

	// Add service header and target user for internal endpoint (ixns internal handler requires X-Target-User-ID)
	req.Header().Set("X-Service-Name", c.serviceName)
	req.Header().Set("X-Target-User-ID", userID)

	resp, err := c.internalClient.BatchGetVideoInteractionStates(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get video interaction states: %w", err)
	}

	states := make(map[string]*VideoInteractionState, len(resp.Msg.States))
	for videoID, state := range resp.Msg.States {
		states[videoID] = &VideoInteractionState{
			IsLiked:      state.IsLiked,
			IsBookmarked: state.IsBookmarked,
		}
	}

	return states, nil
}

// VideoInteractionState represents interaction state for a video
type VideoInteractionState struct {
	IsLiked     bool
	IsBookmarked bool
}
