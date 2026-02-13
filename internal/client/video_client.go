package client

import (
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"git.xsenth.com/neosenth/vihi-gen-go/video/v1/videov1connect"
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

// VideoSearchResult represents a video search result (FeedVideo-shaped when from feed client).
// Uses Caption (aligned with video/feed schema); ThumbnailURL and other playback fields from flattened FeedVideo.
type VideoSearchResult struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	Caption          *string // Video caption (user-facing text; was description)
	ThumbnailURL     *string
	ViewCount        int64
	LikeCount        int64
	CommentCount     int64
	ShareCount       int64
	BookmarkCount    int64
	IsLiked          bool
	IsBookmarked     bool
	CreatorUsername  string
	CreatorAvatarURL *string
	PublishedAt      *time.Time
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

// Video and hashtag discovery are provided by FeedClient (FeedService).
// Set FEED_SERVICE_URL and use the feed client for SearchVideos/SearchHashtags.
