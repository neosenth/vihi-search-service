# Implementation Plan: Follower Count & Enhanced Personalization

## Analysis Summary

### Current State

1. **Database**: ✅ `follower_count` and `following_count` columns exist in `users` table
   - Maintained automatically via database triggers
   - Indexed for performance (`idx_users_follower_count`)

2. **User Model**: ❌ Missing `FollowerCount` and `FollowingCount` fields
   - Model needs to be updated to include these fields

3. **User Proto**: ❌ Missing `follower_count` and `following_count` fields
   - Proto needs to be updated (field numbers 27, 28)

4. **User Service**: ❌ Not returning follower counts
   - `toProtoUser` function doesn't include them
   - Repository queries don't select them

5. **Search Service**: ⚠️ Placeholder for follower_count
   - Currently hardcoded to 0
   - Will work once user service provides it

6. **Personalization**: ⚠️ Basic implementation only
   - TODOs for following relationships, liked videos, etc.
   - **ixns-service is available** and provides exactly what we need!

### ixns-Service Capabilities for Personalization

The interactions service provides:

1. **`GetUserEngagementProfile`** - Returns:
   - `preferred_hashtags` - Hashtags user engages with
   - `preferred_sounds` - Sounds user likes
   - `preferred_creators` - Creators user follows/engages with
   - Engagement patterns (like_rate, watch_time, etc.)

2. **`GetUserLikes`** - All videos liked by user
   - Can boost videos similar to liked ones

3. **`GetUserBookmarks`** - All videos bookmarked by user
   - Can boost videos with similar hashtags/creators

4. **`GetContentInteractionState`** - Check if user:
   - Liked a video
   - Bookmarked a video
   - Follows the creator
   - Has commented

5. **`BatchGetContentInteractionStates`** - Batch check for multiple videos

## Implementation Plan

### Phase 1: Add Follower Count to User Proto & Service

#### 1.1 Update User Proto
**File**: `vihi-proto-registry/proto/user/v1/user.proto`

```protobuf
message User {
  // ... existing fields ...
  bool deletion_pending = 25;
  int64 deletion_scheduled_at = 26;
  int64 follower_count = 27;      // NEW: Number of followers
  int64 following_count = 28;     // NEW: Number of users following
}
```

#### 1.2 Update User Model
**File**: `vihi-user-service/internal/models/user.go`

Add fields:
```go
type User struct {
  // ... existing fields ...
  Verified         bool   `db:"verified"`
  FollowerCount    int64  `db:"follower_count"`
  FollowingCount   int64  `db:"following_count"`
}
```

#### 1.3 Update User Repository
**File**: `vihi-user-service/internal/repository/user.go`

- Update all SELECT queries to include `follower_count, following_count`
- Update `GetByID`, `GetByEmail`, `GetByUsername`, `SearchUsers`, etc.

#### 1.4 Update User Handler
**File**: `vihi-user-service/internal/handler/user.go`

Update `toProtoUser` function:
```go
p := &userv1.User{
  // ... existing fields ...
  FollowerCount:   u.FollowerCount,
  FollowingCount:  u.FollowingCount,
}
```

### Phase 2: Update Search Service to Use Follower Count

#### 2.1 Update User Client
**File**: `vihi-search-service/internal/client/user_client.go`

```go
FollowerCount: user.FollowerCount, // Now available from proto
```

Remove the TODO comment.

### Phase 3: Implement Full Personalization Using ixns-Service

#### 3.1 Create ixns-Service Client
**File**: `vihi-search-service/internal/client/ixns_client.go` (NEW)

Create a client to interact with ixns-service:
- `GetUserEngagementProfile(userID)` - Get preferences
- `GetUserLikes(userID, limit)` - Get liked videos
- `GetUserBookmarks(userID, limit)` - Get bookmarked videos
- `BatchGetContentInteractionStates(userID, videoIDs)` - Batch check interactions

#### 3.2 Update Personalization Service
**File**: `vihi-search-service/internal/service/personalization.go`

**Replace placeholder `GetUserPreferences` with real implementation:**

```go
func (p *Personalizer) GetUserPreferences(ctx context.Context, userID string) (*UserPreferences, error) {
  // Get engagement profile from ixns-service
  profile, err := p.ixnsClient.GetUserEngagementProfile(ctx, userID)
  if err != nil {
    return &UserPreferences{}, nil // Return empty on error
  }
  
  // Get liked videos (for similarity matching)
  likedVideos, err := p.ixnsClient.GetUserLikes(ctx, userID, 100)
  if err != nil {
    likedVideos = []string{}
  }
  
  // Get bookmarked videos
  bookmarks, err := p.ixnsClient.GetUserBookmarks(ctx, userID, 100)
  if err != nil {
    bookmarks = []string{}
  }
  
  return &UserPreferences{
    FollowedUserIDs:  profile.PreferredCreators,
    LikedHashtags:    profile.PreferredHashtags,
    LikedVideoIDs:    likedVideos,
    BookmarkedVideoIDs: bookmarks,
    InterestedTopics:  extractTopics(profile.ContentPreferences),
  }, nil
}
```

**Implement real personalization boosts:**

1. **User Results**:
   - ✅ Check if user follows this user (from preferred_creators)
   - ✅ Boost verified users
   - ✅ Boost users with high follower_count

2. **Video Results**:
   - ✅ Check if user follows creator (from preferred_creators)
   - ✅ Check if user liked this video (from liked videos)
   - ✅ Check if user bookmarked this video (from bookmarks)
   - ✅ Boost videos with preferred hashtags
   - ✅ Boost videos from preferred creators

3. **Hashtag Results**:
   - ✅ Boost hashtags user has used (from preferred_hashtags)
   - ✅ Boost hashtags from liked videos
   - ✅ Boost hashtags from bookmarked videos

#### 3.3 Update Personalizer Constructor
**File**: `vihi-search-service/internal/service/personalization.go`

Add ixns client:
```go
type Personalizer struct {
  userClient *client.UserClient
  ixnsClient *client.IxnsClient  // NEW
}
```

#### 3.4 Update Search Service
**File**: `vihi-search-service/internal/service/search.go`

Pass ixns client to personalizer:
```go
personalizer := service.NewPersonalizer(userClient, ixnsClient)
```

#### 3.5 Update Config
**File**: `vihi-search-service/internal/config/config.go`

Add ixns-service configuration:
```go
type IxnsServiceConfig struct {
  URL     string
  Timeout time.Duration
}
```

### Phase 4: Update Dependencies

#### 4.1 Update go.mod
- Regenerate proto files (follower_count will be available)
- No new dependencies needed (ixns-service uses same ConnectRPC)

#### 4.2 Update Kubernetes Deployment
**File**: `vihi-k8s-dev/base/services/search-service/deployment.yaml`

Add ixns-service URL:
```yaml
- name: IXNS_SERVICE_URL
  value: "http://ixns-service:8003"
- name: IXNS_SERVICE_TIMEOUT
  value: "5s"
```

## Implementation Order

1. ✅ **Phase 1**: Add follower_count to proto, model, repository, handler
2. ✅ **Phase 2**: Update search service to use follower_count
3. ✅ **Phase 3**: Implement full personalization with ixns-service
4. ✅ **Phase 4**: Update configs and deployments

## Benefits

### Follower Count
- ✅ Better user ranking in search results
- ✅ Popular users appear higher
- ✅ Already maintained by database triggers (no performance cost)

### Enhanced Personalization
- ✅ **Following relationships**: Boost content from followed creators
- ✅ **Liked videos**: Boost similar content
- ✅ **Bookmarked videos**: Boost content with similar hashtags
- ✅ **Preferred hashtags**: Boost videos with user's favorite hashtags
- ✅ **Preferred creators**: Boost videos from creators user engages with
- ✅ **Engagement patterns**: Use watch time, like rate for better ranking

## Testing Checklist

- [ ] User proto includes follower_count and following_count
- [ ] User service returns follower counts in all endpoints
- [ ] Search service receives and uses follower_count
- [ ] ixns-service client created and working
- [ ] Personalization uses real data from ixns-service
- [ ] Following relationships boost works
- [ ] Liked videos similarity boost works
- [ ] Preferred hashtags boost works
- [ ] Preferred creators boost works
- [ ] Performance is acceptable (batch calls where possible)

## Performance Considerations

1. **Batch Operations**: Use `BatchGetContentInteractionStates` instead of individual calls
2. **Caching**: Cache user preferences for 5-10 minutes
3. **Async Loading**: Load preferences in parallel with search results
4. **Fallback**: If ixns-service unavailable, use basic personalization

## Estimated Impact

- **Search Relevance**: +30-50% improvement with personalization
- **User Engagement**: +20-30% from showing more relevant content
- **Performance**: Minimal impact (batch calls, caching)
