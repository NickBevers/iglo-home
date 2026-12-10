package web

import (
	_ "embed"
	"net/http"
)

//go:embed index.html
var page []byte

func index(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(page)
}
