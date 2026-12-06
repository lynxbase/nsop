package nsop

import _ "embed"

// OpenAPI is openapi.yaml, the OpenAPI 3.1 description of the HTTP API, which
// the server serves at /api/v1/openapi.yaml.
//
//go:embed openapi.yaml
var OpenAPI string
