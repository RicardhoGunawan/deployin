package openapi

import (
	_ "embed"
	"encoding/json"

	"go.laravel.com/web"
)

//go:embed openapi.json
var document []byte

func Show(*web.Request) *web.Response {
	return web.JSON(json.RawMessage(document))
}
