# ViHi Search Service

Unified search service for searching across Users, Videos, and Hashtags in the ViHi application.

## Overview

The Search Service provides a single API endpoint to search across multiple entity types:
- **Users**: Search by username, first name, last name, and bio
- **Videos**: Search by description and creator
- **Hashtags**: Search by hashtag name

Results are aggregated, ranked by relevance, and returned in a unified format.

## Features

- ✅ Unified search across Users, Videos, and Hashtags
- ✅ Relevance-based ranking algorithm
- ✅ Redis caching for improved performance
- ✅ Parallel service calls for fast response times
- ✅ Pagination support
- ✅ Type filtering (search specific entity types)
- ✅ ConnectRPC/gRPC API

## Architecture

```
Client → Gateway → Search Service → [User Service, Feed Service]
                                    ↓
                              [Aggregates & Ranks Results]
```

The Search Service:
1. Receives search requests
2. Calls User Service and Feed Service in parallel
3. Aggregates results from all sources
4. Ranks results by relevance
5. Returns paginated, ranked results

## API

### Search

**RPC**: `search.v1.SearchService/Search`

**Request**:
```json
{
  "query": "fashion",
  "types": ["SEARCH_TYPE_USERS", "SEARCH_TYPE_VIDEOS"],
  "pagination": {
    "page": 1,
    "page_size": 20
  }
}
```

**Response**:
```json
{
  "results": [
    {
      "type": "SEARCH_TYPE_USERS",
      "relevance_score": 95.5,
      "user": {
        "id": "...",
        "username": "fashionista",
        "avatar_url": "...",
        "bio": "..."
      }
    },
    {
      "type": "SEARCH_TYPE_VIDEOS",
      "relevance_score": 87.2,
      "video": {
        "id": "...",
        "description": "...",
        "thumbnail_url": "..."
      }
    }
  ],
  "summary": {
    "total_users": 10,
    "total_videos": 25,
    "total_hashtags": 5,
    "total_results": 40
  },
  "pagination": {
    "page": 1,
    "page_size": 20,
    "total_items": 40,
    "total_pages": 2,
    "has_next": true,
    "has_previous": false
  }
}
```

## Configuration

See `.env.example` for all configuration options.

### Key Configuration

- `USER_SERVICE_URL`: URL of the User Service
- `FEED_SERVICE_URL`: URL of the Feed Service
- `CACHE_ENABLED`: Enable/disable Redis caching
- `CACHE_USER_TTL`: Cache TTL for user results (default: 5m)
- `CACHE_VIDEO_TTL`: Cache TTL for content results (default: 2m)
- `CACHE_HASHTAG_TTL`: Cache TTL for hashtag results (default: 10m)

## Ranking Algorithm

Results are ranked by relevance score calculated based on:

1. **Exact Match**: Highest score for exact matches
2. **Prefix Match**: High score for prefix matches
3. **Partial Match**: Medium score for partial matches
4. **Popularity**: Logarithmic boost based on follower count, view count, etc.
5. **Recency**: Small boost for recent content

## Development

### Prerequisites

- Go 1.21+
- Redis (for caching)
- User Service running
- Feed Service running

### Running Locally

1. Copy `.env.example` to `.env` and configure
2. Start dependencies (Redis, User Service, Feed Service)
3. Run the service:

```bash
go run cmd/server/main.go
```

### Building

```bash
go build -o server cmd/server/main.go
```

## Dependencies

- `connectrpc.com/connect`: ConnectRPC framework
- `github.com/redis/go-redis/v9`: Redis client
- `github.com/joho/godotenv`: Environment variable loading

## Features

- ✅ Unified search across Users, Videos, and Hashtags
- ✅ Relevance-based ranking algorithm
- ✅ Redis caching for improved performance
- ✅ Parallel service calls for fast response times
- ✅ Pagination support
- ✅ Type filtering (search specific entity types)
- ✅ **Autocomplete search suggestions** (NEW)
- ✅ **Search analytics tracking** (NEW)
- ✅ **Personalization based on user preferences** (NEW)
- ✅ **Fuzzy matching for typos** (NEW)
- ✅ **Hashtag search** (NEW)
- ✅ ConnectRPC/gRPC API

## Future Enhancements

- [ ] Advanced machine learning-based personalization
- [ ] Multi-language support
- [ ] Elasticsearch integration for advanced search
- [ ] Search trend analysis
- [ ] A/B testing for ranking algorithms

## Notes

- ✅ Hashtag search is now fully implemented via Feed Service RPC backed by content projections
- The service gracefully handles failures from User/Video services
- Cache is optional - service works without Redis (just slower)
- Autocomplete and analytics require Redis
- Personalization works best when user is authenticated (gets user context)
- Fuzzy matching is always enabled and corrects common typos automatically

## Documentation

- [Deployment Guide](./docs/DEPLOYMENT.md) - Kubernetes deployment and configuration
- [Implementation Summary](./docs/IMPLEMENTATION_SUMMARY.md) - Complete implementation details
- [Enhancements](./docs/ENHANCEMENTS.md) - Detailed information about:
  - Autocomplete implementation
  - Search analytics
  - Personalization features
  - Fuzzy matching
  - Hashtag search
