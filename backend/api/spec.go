// Package api embarque le contrat OpenAPI servi par l'API et vérifié par les tests.
package api

import _ "embed"

//go:embed openapi.yaml
var Spec []byte
