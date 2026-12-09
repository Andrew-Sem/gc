package ui

import (
	"embed"
	"net/http"
)

//go:embed static
var static embed.FS

const (
	HTMXVersion = "2.0.11"
	HTMXPath    = "/static/htmx.min.js"
	HTMXConfig  = `{"responseHandling":[` +
		`{"code":"204","swap":false},` +
		`{"code":"[23]..","swap":true},` +
		`{"code":"422","swap":true},` +
		`{"code":"502","swap":true,"error":true},` +
		`{"code":"[45]..","swap":false,"error":true}]}`

	StylesPath  = "/static/app.css"
	ScriptPath  = "/static/app.js"
	FaviconPath = "/static/favicon.svg"

	UISDKVersion = "0.1.0-beta.23"
	UISDKPath    = "/static/ui-sdk/web.js"
)

func Static() http.Handler {
	return http.FileServerFS(static)
}
