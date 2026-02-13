package aggregator

import (
	"math"
	"sort"
	"strings"
	"time"

	"vihi-search-service/internal/client"

	searchv1 "git.xsenth.com/neosenth/vihi-gen-go/search/v1"
)

// SimilarityFunc returns a similarity score in [0, 1] between two strings (e.g. for fuzzy/typo matching).
// If nil, no fuzzy boost is applied in user relevance.
type SimilarityFunc func(a, b string) float64

// ResultAggregator aggregates and ranks search results from multiple sources
type ResultAggregator struct {
	similarityFunc SimilarityFunc
}

// NewResultAggregator creates a new result aggregator. Pass a non-nil similarityFunc (e.g. service.CalculateSimilarity)
// to boost user results by string similarity for typo-tolerant ranking.
func NewResultAggregator(similarityFunc SimilarityFunc) *ResultAggregator {
	return &ResultAggregator{similarityFunc: similarityFunc}
}

// AggregateAndRank combines results from all sources and ranks them by relevance
func (a *ResultAggregator) AggregateAndRank(
	query string,
	userResults []*client.UserSearchResult,
	videoResults []*client.VideoSearchResult,
	hashtagResults []*client.HashtagSearchResult,
) []*searchv1.SearchResult {
	queryLower := strings.ToLower(strings.TrimSpace(query))
	results := make([]*searchv1.SearchResult, 0)

	// Add user results
	for _, user := range userResults {
		score := a.calculateUserRelevance(user, queryLower)
		results = append(results, &searchv1.SearchResult{
			Type:           searchv1.SearchType_SEARCH_TYPE_USERS,
			RelevanceScore: score,
			Entity: &searchv1.SearchResult_User{
				User: &searchv1.UserResult{
					Id:            user.ID.String(),
					Username:      user.Username,
					AvatarUrl:     getStringValue(user.AvatarURL),
					Bio:           getStringValue(user.Bio),
					FollowerCount: user.FollowerCount,
					FirstName:     getStringValue(user.FirstName),
					LastName:      getStringValue(user.LastName),
				},
			},
		})
	}

	// Add video results
	for _, video := range videoResults {
		score := a.calculateVideoRelevance(video, queryLower)
		results = append(results, &searchv1.SearchResult{
			Type:           searchv1.SearchType_SEARCH_TYPE_VIDEOS,
			RelevanceScore: score,
			Entity: &searchv1.SearchResult_Video{
				Video: &searchv1.VideoResult{
					Id:               video.ID.String(),
					UserId:           video.UserID.String(),
					Description:      getStringValue(video.Caption), // Caption from feed/video schema
					ThumbnailUrl:     getStringValue(video.ThumbnailURL),
					ViewCount:        video.ViewCount,
					LikeCount:        video.LikeCount,
					CreatorUsername:  video.CreatorUsername,
					CreatorAvatarUrl: getStringValue(video.CreatorAvatarURL),
					PublishedAt:      getUnixTime(video.PublishedAt),
					// After regenerating vihi-gen-go from search.proto with comment_count, share_count, bookmark_count, is_liked, is_bookmarked, set:
					// CommentCount: video.CommentCount, ShareCount: video.ShareCount, BookmarkCount: video.BookmarkCount, IsLiked: video.IsLiked, IsBookmarked: video.IsBookmarked
				},
			},
		})
	}

	// Add hashtag results
	for _, hashtag := range hashtagResults {
		score := a.calculateHashtagRelevance(hashtag, queryLower)
		results = append(results, &searchv1.SearchResult{
			Type:           searchv1.SearchType_SEARCH_TYPE_HASHTAGS,
			RelevanceScore: score,
			Entity: &searchv1.SearchResult_Hashtag{
				Hashtag: &searchv1.HashtagResult{
					Id:       hashtag.ID.String(),
					Name:     hashtag.Name,
					UseCount: hashtag.UseCount,
				},
			},
		})
	}

	// Sort by relevance score (descending)
	sort.Slice(results, func(i, j int) bool {
		return results[i].RelevanceScore > results[j].RelevanceScore
	})

	return results
}

// calculateUserRelevance calculates relevance score for a user result.
// When a.similarityFunc is set, adds a fuzzy boost so typo matches (e.g. "jhon" vs "john") rank higher.
func (a *ResultAggregator) calculateUserRelevance(user *client.UserSearchResult, queryLower string) float64 {
	score := 0.0
	usernameLower := strings.ToLower(user.Username)

	// Exact match gets highest score
	if usernameLower == queryLower {
		score += 100.0
	} else if strings.HasPrefix(usernameLower, queryLower) {
		// Prefix match gets high score
		score += 50.0
	} else if strings.Contains(usernameLower, queryLower) {
		// Partial match gets medium score
		score += 20.0
	}

	// Check first name and last name
	if user.FirstName != nil {
		firstNameLower := strings.ToLower(*user.FirstName)
		if firstNameLower == queryLower {
			score += 80.0
		} else if strings.HasPrefix(firstNameLower, queryLower) {
			score += 40.0
		} else if strings.Contains(firstNameLower, queryLower) {
			score += 15.0
		}
	}

	if user.LastName != nil {
		lastNameLower := strings.ToLower(*user.LastName)
		if lastNameLower == queryLower {
			score += 80.0
		} else if strings.HasPrefix(lastNameLower, queryLower) {
			score += 40.0
		} else if strings.Contains(lastNameLower, queryLower) {
			score += 15.0
		}
	}

	// Check bio
	if user.Bio != nil {
		bioLower := strings.ToLower(*user.Bio)
		if strings.Contains(bioLower, queryLower) {
			score += 10.0
		}
	}

	// Fuzzy similarity boost (typo-tolerant): when similarityFunc is set, boost by max similarity across username/first/last
	if a.similarityFunc != nil {
		sim := a.similarityFunc(queryLower, usernameLower)
		if user.FirstName != nil {
			if s := a.similarityFunc(queryLower, strings.ToLower(*user.FirstName)); s > sim {
				sim = s
			}
		}
		if user.LastName != nil {
			if s := a.similarityFunc(queryLower, strings.ToLower(*user.LastName)); s > sim {
				sim = s
			}
		}
		score += sim * 30.0
	}

	// Add follower count boost (logarithmic to prevent dominance)
	if user.FollowerCount > 0 {
		score += math.Log10(float64(user.FollowerCount)+1) * 5
	}

	return score
}

// calculateVideoRelevance calculates relevance score for a video result
func (a *ResultAggregator) calculateVideoRelevance(video *client.VideoSearchResult, queryLower string) float64 {
	score := 0.0

	// Check caption (video/feed schema)
	if video.Caption != nil {
		descLower := strings.ToLower(*video.Caption)
		if strings.Contains(descLower, queryLower) {
			// Count occurrences for better ranking
			occurrences := strings.Count(descLower, queryLower)
			score += float64(occurrences) * 15.0

			// Boost if query appears at the beginning
			if strings.HasPrefix(descLower, queryLower) {
				score += 20.0
			}
		}
	}

	// Check creator username
	creatorLower := strings.ToLower(video.CreatorUsername)
	if strings.Contains(creatorLower, queryLower) {
		score += 10.0
	}

	// Add view count boost (logarithmic)
	if video.ViewCount > 0 {
		score += math.Log10(float64(video.ViewCount)+1) * 2
	}

	// Add like count boost (logarithmic)
	if video.LikeCount > 0 {
		score += math.Log10(float64(video.LikeCount)+1) * 1.5
	}

	// Recency boost (recent videos get slight boost)
	if video.PublishedAt != nil {
		daysSincePublished := time.Since(*video.PublishedAt).Hours() / 24
		if daysSincePublished < 7 {
			score += 5.0 // Boost for videos less than a week old
		} else if daysSincePublished < 30 {
			score += 2.0 // Small boost for videos less than a month old
		}
	}

	return score
}

// calculateHashtagRelevance calculates relevance score for a hashtag result
func (a *ResultAggregator) calculateHashtagRelevance(hashtag *client.HashtagSearchResult, queryLower string) float64 {
	score := 0.0
	nameLower := strings.ToLower(hashtag.Name)

	// Remove # from query if present
	queryClean := strings.TrimPrefix(queryLower, "#")

	// Exact match gets highest score
	if nameLower == queryClean {
		score += 100.0
	} else if strings.HasPrefix(nameLower, queryClean) {
		// Prefix match gets high score
		score += 50.0
	} else if strings.Contains(nameLower, queryClean) {
		// Partial match gets medium score
		score += 20.0
	}

	// Add use count boost (logarithmic)
	if hashtag.UseCount > 0 {
		score += math.Log10(float64(hashtag.UseCount)+1) * 3
	}

	return score
}

// Helper functions
func getStringValue(ptr *string) string {
	if ptr == nil {
		return ""
	}
	return *ptr
}

func getUnixTime(t *time.Time) int64 {
	if t == nil {
		return 0
	}
	return t.Unix()
}
