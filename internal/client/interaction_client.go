package client

import (
	"context"
	"fmt"
	"time"

	"connectrpc.com/connect"

	commonv1 "git.xsenth.com/neosenth/vihi-gen-go/common/v1"
	interactionv1 "git.xsenth.com/neosenth/vihi-gen-go/interaction/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/interaction/v1/interactionv1connect"

	"vihi-search-service/internal/middleware"
)

// InteractionClient handles communication with the Interaction Service
type InteractionClient struct {
	client         interactionv1connect.InteractionServiceClient
	internalClient interactionv1connect.InternalInteractionServiceClient
	config         InteractionClientConfig
	serviceName    string // Name of this service for service-to-service calls
}

// InteractionClientConfig holds configuration for the interaction client
type InteractionClientConfig struct {
	BaseURL     string
	Timeout     time.Duration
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

// NewInteractionClient creates a new Interaction Service client.
// Uses HTTP/2 (h2c) for consistency with user and video clients and gRPC/Connect.
func NewInteractionClient(cfg InteractionClientConfig) *InteractionClient {
	httpClient := newHTTP2Client(cfg.Timeout)

	client := interactionv1connect.NewInteractionServiceClient(
		httpClient,
		cfg.BaseURL,
		connect.WithGRPC(),
	)
	internalClient := interactionv1connect.NewInternalInteractionServiceClient(
		httpClient,
		cfg.BaseURL,
		connect.WithGRPC(),
	)

	return &InteractionClient{
		client:         client,
		internalClient: internalClient,
		config:         cfg,
		serviceName:    cfg.ServiceName,
	}
}

// GetUserEngagementProfile retrieves user engagement profile for personalization (internal endpoint)
func (c *InteractionClient) GetUserEngagementProfile(ctx context.Context, userID string) (*UserEngagementProfile, error) {
	req := connect.NewRequest(&interactionv1.GetUserEngagementProfileRequest{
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
		PreferredHashtags:   resp.Msg.PreferredHashtags,
		PreferredSounds:     resp.Msg.PreferredSounds,
		PreferredCreators:   resp.Msg.PreferredCreators,
		ContentPreferences: contentPrefs,
	}

	return profile, nil
}

// GetUserLikes retrieves video IDs that the user has liked.
// Forwards gateway auth headers when caller is authenticated so interaction-service accepts the request.
func (c *InteractionClient) GetUserLikes(ctx context.Context, userID string, limit int) ([]string, error) {
	req := connect.NewRequest(&interactionv1.GetUserLikesRequest{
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
// Interaction-service resolves user from context only; we must forward gateway auth headers.
func (c *InteractionClient) GetUserBookmarks(ctx context.Context, userID string, limit int) ([]string, error) {
	req := connect.NewRequest(&interactionv1.GetUserBookmarksRequest{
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
func (c *InteractionClient) BatchGetVideoInteractionStates(ctx context.Context, userID string, videoIDs []string) (map[string]*VideoInteractionState, error) {
	if len(videoIDs) == 0 {
		return make(map[string]*VideoInteractionState), nil
	}

	req := connect.NewRequest(&interactionv1.BatchGetVideoInteractionStatesRequest{
		VideoIds: videoIDs,
	})

	// Add service header and target user for internal endpoint (interaction internal handler requires X-Target-User-ID)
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
	IsLiked      bool
	IsBookmarked bool
}
