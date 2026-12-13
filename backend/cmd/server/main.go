package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/agsti/mytube/backend/internal/httpapi"
	"github.com/agsti/mytube/backend/internal/youtube"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "health" {
		os.Exit(health())
	}
	port := env("PORT", "8080")
	api := httpapi.New(youtube.YTDLP{Bin: env("YTDLP_BIN", "yt-dlp")}, os.Getenv("STATIC_DIR"))
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func health() int {
	port := env("PORT", "8080")
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/api/health")
	if err != nil {
		log.Printf("health check failed: %v", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Printf("health check status %d", resp.StatusCode)
		return 1
	}
	return 0
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
