package aggregator

import (
	"testing"

	feedv1 "git.xsenth.com/neosenth/vihi-gen-go/feed/v1"
	gigv1 "git.xsenth.com/neosenth/vihi-gen-go/gig/v1"
	searchv1 "git.xsenth.com/neosenth/vihi-gen-go/search/v1"
	"github.com/google/uuid"

	"vihi-search-service/internal/client"
)

// AggregateAndRank must surface distance_km + gig on the emitted ContentResult so
// the app renders distance/gig without a per-item GetFeedItem round-trip (the N+1).
func TestAggregateAndRank_ContentCarriesDistanceAndGig(t *testing.T) {
	gigID := uuid.New().String()
	contentResults := []*client.ContentSearchResult{
		{
			ID:          uuid.New(),
			ContentID:   "content-1",
			UserID:      uuid.New(),
			ContentType: "gig_post",
			DistanceKm:  3.5,
			Gig: &feedv1.GigSummary{
				GigId:        gigID,
				GigType:      gigv1.GigType_GIG_TYPE_ONSITE,
				LocationName: "Koramangala",
				Urgency:      gigv1.GigUrgency_GIG_URGENCY_URGENT,
			},
		},
		{
			ID:          uuid.New(),
			ContentID:   "content-2",
			UserID:      uuid.New(),
			ContentType: "video",
			// No distance / gig for a plain video.
		},
	}

	agg := NewResultAggregator(nil)
	results := agg.AggregateAndRank("query", nil, contentResults, nil)

	byContentID := map[string]*searchv1.ContentResult{}
	for _, r := range results {
		if c := r.GetContent(); c != nil {
			byContentID[c.GetContentId()] = c
		}
	}

	gigPost := byContentID["content-1"]
	if gigPost == nil {
		t.Fatalf("missing content-1 in results")
	}
	if gigPost.GetDistanceKm() != 3.5 {
		t.Errorf("content-1 DistanceKm = %v, want 3.5", gigPost.GetDistanceKm())
	}
	if gigPost.GetGig() == nil {
		t.Fatalf("content-1 Gig = nil, want populated")
	}
	if gigPost.GetGig().GetGigId() != gigID {
		t.Errorf("content-1 Gig.GigId = %q, want %q", gigPost.GetGig().GetGigId(), gigID)
	}

	video := byContentID["content-2"]
	if video == nil {
		t.Fatalf("missing content-2 in results")
	}
	if video.GetDistanceKm() != 0 {
		t.Errorf("content-2 DistanceKm = %v, want 0", video.GetDistanceKm())
	}
	if video.GetGig() != nil {
		t.Errorf("content-2 Gig = %+v, want nil", video.GetGig())
	}
}
