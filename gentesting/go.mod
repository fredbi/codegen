module github.com/go-openapi/codegen/gentesting

go 1.26.0

require (
	github.com/go-openapi/codegen v0.0.11
	github.com/go-openapi/testify/v2 v2.8.2
	go.yaml.in/yaml/v3 v3.0.6
	golang.org/x/mod v0.43.0
	golang.org/x/tools v0.53.0
)

require golang.org/x/sync v0.25.0 // indirect

replace github.com/go-openapi/codegen => ../

replace github.com/go-openapi/codegen/mangling => ../mangling
