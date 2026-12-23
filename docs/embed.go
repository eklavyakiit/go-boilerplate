package docs

import (
	"embed"
	"net/http"
)

//go:embed index.html openapi.yaml
var files embed.FS

func Handler() http.Handler { return http.StripPrefix("/docs/", http.FileServerFS(files)) }
