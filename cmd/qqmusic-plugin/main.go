package main

import (
	"log"

	"github.com/waygu-music-plugin/qqmusic"
	"github.com/waygu-music-plugin/sdk/desktop"
)

func main() {
	if err := desktop.RunPlatformPlugin(qqmusic.Registration()); err != nil {
		log.Fatal(err)
	}
}
