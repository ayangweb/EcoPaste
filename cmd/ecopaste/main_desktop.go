//go:build windows || linux

package main

import (
	"log"

	"github.com/ayangweb/EcoPaste/internal/desktopapp"
)

func main() {
	if err := desktopapp.Run(); err != nil {
		log.Fatal(err)
	}
}
