module github.com/oddbit-project/blueprint/provider/hmacprovider

go 1.27.5

require (
	github.com/google/uuid v1.6.0
	github.com/oddbit-project/blueprint v0.19.0
	github.com/oddbit-project/blueprint/provider/redis v0.13.0
	github.com/stretchr/testify v1.12.1
)

require (
	filippo.io/edwards25519 v1.2.0 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/dgryski/go-rendezvous v0.0.0-20200823014737-9f7001d12a5f // indirect
	github.com/mattn/go-colorable v0.1.15 // indirect
	github.com/mattn/go-isatty v0.0.22 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/redis/go-redis/v9 v9.14.0 // indirect
	github.com/rs/zerolog v1.35.1 // indirect
	go.step.sm/crypto v0.84.1 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/crypto v0.60.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

replace (
	github.com/oddbit-project/blueprint => ../../
	github.com/oddbit-project/blueprint/provider/redis => ../redis
)
