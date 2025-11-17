package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/playwright-community/playwright-go"
)

func main() {
	// URLs to debug
	urls := map[string]string{
		"boats.com":   "https://www.boats.com/boats-for-sale/?condition=used&boat-type=sail&country=united-kingdom",
		"yachtworld":  "https://www.yachtworld.com/boats-for-sale/condition-used/make-moody/model-376/",
	}

	// Initialize Playwright
	pw, err := playwright.Run()
	if err != nil {
		log.Fatalf("Failed to start playwright: %v", err)
	}
	defer pw.Stop()

	// Launch browser with anti-detection
	browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true),
		Args: []string{
			"--no-sandbox",
			"--disable-setuid-sandbox",
			"--disable-blink-features=AutomationControlled",
			"--window-size=1920,1080",
		},
	})
	if err != nil {
		log.Fatalf("Failed to launch browser: %v", err)
	}
	defer browser.Close()

	for name, url := range urls {
		log.Printf("Fetching %s...", name)

		page, err := browser.NewPage(playwright.BrowserNewPageOptions{
			UserAgent: playwright.String("Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"),
			Viewport: &playwright.Size{
				Width:  1920,
				Height: 1080,
			},
		})
		if err != nil {
			log.Printf("Failed to create page for %s: %v", name, err)
			continue
		}

		page.SetDefaultTimeout(45000)

		// Add init script to mask automation
		page.AddInitScript(playwright.Script{
			Content: playwright.String(`
				Object.defineProperty(navigator, 'webdriver', {
					get: () => undefined
				});
				window.chrome = { runtime: {} };
			`),
		})

		_, err = page.Goto(url, playwright.PageGotoOptions{
			WaitUntil: playwright.WaitUntilStateDomcontentloaded,
			Timeout:   playwright.Float(45000),
		})
		if err != nil {
			log.Printf("Failed to navigate to %s: %v", name, err)
			page.Close()
			continue
		}

		// Wait for network idle
		page.WaitForLoadState(playwright.PageWaitForLoadStateOptions{
			State:   playwright.LoadStateNetworkidle,
			Timeout: playwright.Float(10000),
		})

		// Wait a bit more for dynamic content
		time.Sleep(3 * time.Second)

		// Get HTML
		content, err := page.Content()
		if err != nil {
			log.Printf("Failed to get content for %s: %v", name, err)
			page.Close()
			continue
		}

		// Save to file
		filename := fmt.Sprintf("debug_%s.html", name)
		if err := os.WriteFile(filename, []byte(content), 0644); err != nil {
			log.Printf("Failed to write %s: %v", filename, err)
		} else {
			log.Printf("Saved %s (%d bytes)", filename, len(content))
		}

		// Also get a screenshot
		screenshotFile := fmt.Sprintf("debug_%s.png", name)
		_, err = page.Screenshot(playwright.PageScreenshotOptions{
			Path: playwright.String(screenshotFile),
		})
		if err != nil {
			log.Printf("Failed to take screenshot for %s: %v", name, err)
		} else {
			log.Printf("Saved screenshot %s", screenshotFile)
		}

		page.Close()
	}

	log.Println("Done! Check the debug_*.html files for the actual HTML structure")
}
