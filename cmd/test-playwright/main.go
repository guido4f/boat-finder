package main

import (
	"fmt"
	"log"
	"os"

	"github.com/playwright-community/playwright-go"
)

func main() {
	log.Println("Testing Playwright installation...")
	log.Println("HOME:", os.Getenv("HOME"))
	log.Println("PLAYWRIGHT_BROWSERS_PATH:", os.Getenv("PLAYWRIGHT_BROWSERS_PATH"))

	// Try to run Playwright
	pw, err := playwright.Run()
	if err != nil {
		log.Fatalf("Failed to start playwright: %v", err)
	}
	defer pw.Stop()

	fmt.Println("✓ Playwright started successfully!")

	// Try to launch browser
	browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true),
	})
	if err != nil {
		log.Fatalf("Failed to launch browser: %v", err)
	}
	defer browser.Close()

	fmt.Println("✓ Browser launched successfully!")
	fmt.Println("Playwright is working correctly!")
}
