package cache

import (
	"testing"

	searchv1 "git.xsenth.com/neosenth/vihi-gen-go/search/v1"
)

func TestGetSearchKeyIncludesSummaryScope(t *testing.T) {
	cache := NewRedisCache(nil, "vihi")
	types := []searchv1.SearchType{searchv1.SearchType_SEARCH_TYPE_USERS}

	requestedKey := cache.getSearchKey("savinay", types, false)
	allSummaryKey := cache.getSearchKey("savinay", types, true)

	if requestedKey == allSummaryKey {
		t.Fatalf("cache keys should differ when includeAllTypeSummary changes")
	}
}
