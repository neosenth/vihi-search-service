package client

import (
	"testing"

	feedv1 "git.xsenth.com/neosenth/vihi-gen-go/feed/v1"
	gigv1 "git.xsenth.com/neosenth/vihi-gen-go/gig/v1"
	"github.com/google/uuid"
)

// feedItemToSearchResult must carry the now-enriched distance_km + gig straight
// through from the feed FeedItem (Case A): feed-service already computes and
// privacy-gates these, so search passes them through unchanged.
func TestFeedItemToSearchResult_MapsDistanceAndGig(t *testing.T) {
	heroID := uuid.New().String()
	creatorID := uuid.New().String()
	gigID := uuid.New().String()

	item := &feedv1.FeedItem{
		HeroMediaAssetId: heroID,
		ContentId:        "content-123",
		CreatorId:        creatorID,
		ContentType:      "gig_post",
		DistanceKm:       4.2,
		Gig: &feedv1.GigSummary{
			GigId:        gigID,
			GigType:      gigv1.GigType_GIG_TYPE_ONSITE,
			LocationName: "Indiranagar",
			Urgency:      gigv1.GigUrgency_GIG_URGENCY_URGENT,
		},
	}

	got, err := feedItemToSearchResult(item)
	if err != nil {
		t.Fatalf("feedItemToSearchResult returned error: %v", err)
	}
	if got.DistanceKm != 4.2 {
		t.Errorf("DistanceKm = %v, want 4.2", got.DistanceKm)
	}
	if got.Gig == nil {
		t.Fatalf("Gig = nil, want populated gig summary")
	}
	if got.Gig.GetGigId() != gigID {
		t.Errorf("Gig.GigId = %q, want %q", got.Gig.GetGigId(), gigID)
	}
	if got.Gig.GetLocationName() != "Indiranagar" {
		t.Errorf("Gig.LocationName = %q, want Indiranagar", got.Gig.GetLocationName())
	}
}

// Non-gig content (or content the viewer can't see exact distance for) arrives
// with distance 0 and no gig; search must not fabricate either.
func TestFeedItemToSearchResult_NonGigHasNoDistanceOrGig(t *testing.T) {
	item := &feedv1.FeedItem{
		HeroMediaAssetId: uuid.New().String(),
		ContentId:        "content-456",
		CreatorId:        uuid.New().String(),
		ContentType:      "video",
		DistanceKm:       0,
		// Gig left nil — feed-service omits it for non-gig posts.
	}

	got, err := feedItemToSearchResult(item)
	if err != nil {
		t.Fatalf("feedItemToSearchResult returned error: %v", err)
	}
	if got.DistanceKm != 0 {
		t.Errorf("DistanceKm = %v, want 0 for non-gig", got.DistanceKm)
	}
	if got.Gig != nil {
		t.Errorf("Gig = %+v, want nil for non-gig", got.Gig)
	}
}
