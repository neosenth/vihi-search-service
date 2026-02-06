module vihi-search-service

go 1.25.1

replace git.xsenth.com/neosenth/vihi-gen-go => ../vihi-proto-registry/gen/go

require (
	connectrpc.com/connect v1.19.1
	connectrpc.com/grpcreflect v1.2.0
	git.xsenth.com/neosenth/vihi-gen-go v0.0.47
	github.com/google/uuid v1.5.0
	github.com/joho/godotenv v1.5.1
	github.com/redis/go-redis/v9 v9.3.0
	golang.org/x/net v0.19.0
)

require (
	github.com/cespare/xxhash/v2 v2.2.0 // indirect
	github.com/dgryski/go-rendezvous v0.0.0-20200823014737-9f7001d12a5f // indirect
	golang.org/x/text v0.14.0 // indirect
	google.golang.org/protobuf v1.36.11 // indirect
)
