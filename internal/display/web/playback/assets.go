package playback

import (
	"embed"
	"net/http"
)

//go:embed client.js client.css
var assets embed.FS

func Mount(mux *http.ServeMux, player *Player) {
	files := http.FileServerFS(assets)
	mux.Handle("GET /media/client.js", http.StripPrefix("/media/", files))
	mux.Handle("GET /media/client.css", http.StripPrefix("/media/", files))
	mux.HandleFunc("GET /media/theme.css", playbackTheme)
	if player == nil {
		return
	}
	handle := func(pattern string, fn http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
			fn(w, r)
		})
	}
	handle("GET /media/state", player.state)
	handle("GET /media/source/{key}", player.source)
	handle("GET /media/video/{id}", player.stream)
	handle("POST /media/events/{id}", player.receive)
}
