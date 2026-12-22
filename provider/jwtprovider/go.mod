module github.com/oddbit-project/blueprint/provider/jwtprovider

go 1.27.5

require (
	github.com/golang-jwt/jwt/v5 v5.3.1
	github.com/oddbit-project/blueprint v0.11.0
	github.com/stretchr/testify v1.12.1
)

require go.yaml.in/yaml/v3 v3.0.6 // indirect

replace github.com/oddbit-project/blueprint => ../../
