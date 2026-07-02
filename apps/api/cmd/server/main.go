package main

import "company-brain/api/internal/bootstrap"

func main() {
	// Transfer execution control to the central bootstrap engine
	bootstrap.Run()
}
