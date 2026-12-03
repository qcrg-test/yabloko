package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:dist
var bundle embed.FS

func DemoImpactPhoto(category string) (fs.File, error) {
	return bundle.Open("dist/assets/" + category + "-demo.jpg")
}

func Serve(api http.Handler) http.Handler {
	assets, err := fs.Sub(bundle, "dist")
	if err != nil {
		return api
	}
	if _, err := fs.Stat(assets, "index.html"); err != nil {
		return api
	}
	static := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || strings.HasPrefix(r.URL.Path, "/assets/") {
			static.ServeHTTP(w, r)
			return
		}
		api.ServeHTTP(w, r)
	})
}
