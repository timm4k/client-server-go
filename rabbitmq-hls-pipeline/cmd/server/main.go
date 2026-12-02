package main

import (
	"log"
	"media-pipeline/internal/media"
	"net/http"
	"time"
)

func main() {
	server := &http.Server{
		Addr:              ":8080",
		Handler:           media.Handler("hls"),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Println("[SERVER] HLS: http://localhost:8080/hls/playlist.m3u8")
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
