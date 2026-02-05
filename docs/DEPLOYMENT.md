# Search Service Deployment Guide

This document describes the deployment setup for the vihi-search-service.

## Files Created

### Service Files
- ✅ `Dockerfile` - Multi-stage Docker build (already existed)
- ✅ `.dockerignore` - Docker build exclusions
- ✅ `.netrc.example` - Example for private repository access
- ✅ `Makefile` - Build and development commands

### Kubernetes Files
- ✅ `vihi-k8s-dev/base/services/search-service/deployment.yaml` - Kubernetes deployment
- ✅ `vihi-k8s-dev/base/services/search-service/service.yaml` - Kubernetes service
- ✅ `vihi-k8s-dev/base/services/search-service/kustomization.yaml` - Kustomize configuration

### Gateway Integration
- ✅ Updated `vihi-k8s-dev/base/services/gateway/deployment.yaml` - Added `SERVICE_URL_SEARCH`

## Service Configuration

### Port
- **Container Port**: `8005`
- **Service Port**: `8005`

### Environment Variables

#### Server
- `PORT=8005`
- `HOST=0.0.0.0`
- `SHUTDOWN_TIMEOUT=10s`
- `ENABLE_REFLECTION=true`

#### Redis (Sentinel Mode)
- `REDIS_MODE=sentinel`
- `REDIS_ADDR=valkey.valkey.svc.cluster.local:6379`
- `REDIS_SENTINEL_ADDRS=valkey-headless.valkey.svc.cluster.local:26379`
- `REDIS_MASTER_NAME=myprimary`
- `REDIS_KEY_PREFIX=search-service`
- `REDIS_DB=0`

#### Service URLs
- `USER_SERVICE_URL=http://user-service:8001`
- `VIDEO_SERVICE_URL=http://video-service:8002`
- `USER_SERVICE_TIMEOUT=5s`
- `VIDEO_SERVICE_TIMEOUT=5s`

#### Cache Configuration
- `CACHE_ENABLED=true`
- `CACHE_USER_TTL=5m`
- `CACHE_VIDEO_TTL=2m`
- `CACHE_HASHTAG_TTL=10m`

#### Service Limits
- `DEFAULT_PAGE_SIZE=20`
- `MAX_PAGE_SIZE=100`
- `MAX_QUERY_LENGTH=100`
- `DEFAULT_LIMIT=20`

## Dependencies

### External Services
- **User Service**: Required for user search
- **Video Service**: Required for video and hashtag search
- **Redis/Valkey**: Required for caching and autocomplete

### Secrets
- Uses `shared-secrets` for Redis credentials
- No database secrets needed (stateless service)

## Deployment

### Using ArgoCD (Automatic)
The service is included in the `services-appset.yaml` ApplicationSet, so it will be automatically deployed when:
1. The directory `base/services/search-service` exists
2. ArgoCD syncs the repository

### Manual Deployment
```bash
# Apply the service
kubectl apply -k vihi-k8s-dev/base/services/search-service/

# Check deployment status
kubectl get deployment search-service -n vihi
kubectl get pods -n vihi -l app=search-service

# View logs
kubectl logs -n vihi -l app=search-service -f
```

## Health Checks

### Liveness Probe
- **Path**: `/health`
- **Port**: `8005`
- **Initial Delay**: 10s
- **Period**: 10s
- **Timeout**: 5s

### Readiness Probe
- **Path**: `/ready`
- **Port**: `8005`
- **Initial Delay**: 5s
- **Period**: 5s
- **Timeout**: 3s

## Resource Limits

```yaml
requests:
  cpu: 100m
  memory: 128Mi
limits:
  cpu: 500m
  memory: 512Mi
```

## Image

- **Registry**: `cr.xsenth.com/neosenth/vihi-search-service`
- **Tag**: `0.0.1` (update as needed)
- **Image Pull Secret**: `neosenth-registry-credentials`

## Gateway Integration

The search service follows the [Gateway Integration Guide](../../docs/GATEWAY_INTEGRATION_GUIDE.md). Ensure the following in the gateway deployment.

### Service discovery

- Set **`SERVICE_URL_SEARCH`** (or any `SERVICE_URL_*` that points to the search service URL) so the gateway can discover and route to search. Example:
  - `SERVICE_URL_SEARCH=http://search-service:8005` (Kubernetes)
  - `SERVICE_URL_SEARCH=http://localhost:8005` (local)

Without this, the gateway will not proxy requests to the search service.

### Search is private (auth required)

Search and SearchAutocomplete are **protected** in the search service: they require a valid user (gateway sets `X-User-ID` and `X-Authenticated` after JWT validation). Do **not** add these procedures to the gateway’s public endpoints. Unauthenticated requests will receive 401 from the gateway.

## Building the Docker Image

```bash
# Build locally
make docker-build

# Or with Docker directly
docker build -t cr.xsenth.com/neosenth/vihi-search-service:0.0.1 .

# Push to registry (requires authentication)
docker push cr.xsenth.com/neosenth/vihi-search-service:0.0.1
```

## Local Development

```bash
# Run locally
make run

# Run with hot reload (requires air)
make dev

# Build binary
make build

# Run tests
make test
```

## Troubleshooting

### Service Not Starting
1. Check pod logs: `kubectl logs -n vihi -l app=search-service`
2. Verify Redis connectivity
3. Verify User/Video service URLs are accessible
4. Check resource limits

### Health Check Failing
1. Verify the service is listening on port 8005
2. Check if `/health` endpoint is responding
3. Review readiness probe configuration

### Redis Connection Issues
1. Verify `shared-secrets` contains `REDIS_PASSWORD`
2. Check Redis/Valkey service is running
3. Verify sentinel configuration

## Next Steps

1. **Build and Push Image**: Build the Docker image and push to registry
2. **Update Image Tag**: Update the deployment with the correct image tag
3. **Test Deployment**: Deploy and verify the service is running
4. **Gateway Configuration**: Ensure gateway routes search requests correctly
5. **Monitor**: Set up monitoring and alerting for the service

## Notes

- The search service is **stateless** - no database required
- All data comes from User and Video services
- Caching is handled by Redis/Valkey
- The service uses ConnectRPC/gRPC for communication
