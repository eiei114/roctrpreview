package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const appID = "roctrpreview"

//go:embed web/index.html web/style.css web/app.js web/lineup.js web/favicon.svg web/template-icon.svg web/template-thumbnail.svg
var webFiles embed.FS

type health struct {
	OK      bool   `json:"ok"`
	App     string `json:"app"`
	Version string `json:"version"`
	PID     int    `json:"pid"`
}

func logf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, time.Now().Format("15:04:05")+" "+format+"\n", args...)
}

func newHandler(client *Client) http.Handler {
	web, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	files := http.FileServerFS(web)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		sendJSON(w, http.StatusOK, health{true, appID, version, os.Getpid()})
	})
	mux.HandleFunc("GET /api/charts", func(w http.ResponseWriter, r *http.Request) {
		charts, err := client.Charts(r.URL.Query().Get("fresh") == "1")
		if err != nil {
			logf("charts: %v", err)
			sendJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		sendJSON(w, http.StatusOK, charts)
	})
	mux.HandleFunc("GET /api/search", func(w http.ResponseWriter, r *http.Request) {
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		if query == "" {
			sendJSON(w, http.StatusOK, map[string]any{"games": []Game{}})
			return
		}
		games, err := client.Search(query)
		if err != nil {
			logf("search: %v", err)
			sendJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		sendJSON(w, http.StatusOK, map[string]any{"games": games})
	})
	return mux
}

func sendJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func serve(host string, port int, dir string) error {
	listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return err
	}
	logf("RoCTR Preview %s on %s", version, pageURL(host, port))
	return http.Serve(listener, newHandler(newClient(dir)))
}
