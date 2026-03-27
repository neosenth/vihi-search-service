package client

import (
	"time"

	"github.com/google/uuid"
)

// ContentSearchResult represents a content search result flattened from feed-service.
type ContentSearchResult struct {
	ID               uuid.UUID
	ContentID        string
	UserID           uuid.UUID
	Caption          *string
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
	ContentType      string
	VisibilityState  string
}

// HashtagSearchResult represents a hashtag search result
type HashtagSearchResult struct {
	ID       uuid.UUID
	Name     string
	UseCount int64
}
