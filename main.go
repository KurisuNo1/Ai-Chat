package main

import (
	"log"

	"ai-chat/backend/internal/server"
)

func main() {
	app, err := server.New()
	if err != nil {
		log.Fatalf("create server: %v", err)
	}

	if err := app.Run(); err != nil {
		log.Fatalf("run server: %v", err)
	}
}
