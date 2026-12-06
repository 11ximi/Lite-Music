package main

import (
	"log"

	"github.com/YisuCoder/Lite-Music/internal/app"
)

func main() {
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
