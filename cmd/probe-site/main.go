// Command probe-site renders a page in a real browser and reports what a
// scraper would have to work with: whether the site challenges us, which
// listing links the page carries, whether it publishes structured data, and
// which facet or pagination links exist.
//
// It answers the question that decides how a site can be scraped at all, and
// it is meant to be run by hand against one URL:
//
//	probe-site https://www.theyachtmarket.com/en/boats-for-sale/
package main

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/playwright-community/playwright-go"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: probe-site <url> [listing-path-fragment]")
		os.Exit(2)
	}
	target := os.Args[1]
	fragment := "/boat-for-sale/"
	if len(os.Args) > 2 {
		fragment = os.Args[2]
	}

	pw, err := playwright.Run()
	if err != nil {
		fmt.Println("playwright:", err)
		os.Exit(1)
	}
	defer pw.Stop()

	browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true),
		Args: []string{"--no-sandbox", "--disable-setuid-sandbox", "--disable-dev-shm-usage",
			"--disable-blink-features=AutomationControlled"},
	})
	if err != nil {
		fmt.Println("launch:", err)
		os.Exit(1)
	}
	defer browser.Close()

	page, err := browser.NewPage(playwright.BrowserNewPageOptions{
		UserAgent: playwright.String("Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"),
	})
	if err != nil {
		fmt.Println("new page:", err)
		os.Exit(1)
	}

	resp, err := page.Goto(target, playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		Timeout:   playwright.Float(60000),
	})
	if err != nil {
		fmt.Println("goto:", err)
		os.Exit(1)
	}
	fmt.Printf("HTTP %d for %s\n", resp.Status(), target)

	// A challenge page replaces itself once solved, so poll rather than guess
	// at a fixed wait.
	for i := 1; i <= 8; i++ {
		time.Sleep(5 * time.Second)
		content, _ := page.Content()
		if !strings.Contains(content, "_cf_chl_opt") && !strings.Contains(content, "challenge-platform") {
			fmt.Printf("challenge cleared by t+%ds\n", i*5)
			break
		}
		if i == 8 {
			fmt.Println("STILL CHALLENGED after 40s - this site cannot be scraped this way")
		}
	}

	title, _ := page.Title()
	content, _ := page.Content()
	fmt.Println("title:", title)
	fmt.Println("html bytes:", len(content))

	show := func(label string, re *regexp.Regexp, limit int) []string {
		seen := map[string]bool{}
		for _, m := range re.FindAllString(content, -1) {
			seen[m] = true
		}
		out := make([]string, 0, len(seen))
		for m := range seen {
			out = append(out, m)
		}
		sort.Strings(out)
		fmt.Printf("%s: %d distinct\n", label, len(out))
		for i, m := range out {
			if i >= limit {
				break
			}
			fmt.Println("   ", m)
		}
		return out
	}

	show("listing links ("+fragment+")", regexp.MustCompile(regexp.QuoteMeta(fragment)+`[^"'\s<>]*`), 8)
	show("candidate facet/browse paths", regexp.MustCompile(`/en/boats-for-sale/[^"'\s<>]*`), 20)
	show("pagination hints", regexp.MustCompile(`[?&]page=\d+|/page/\d+`), 8)

	fmt.Println("structured data present:", strings.Contains(content, "application/ld+json"))
	for i, m := range regexp.MustCompile(`(?s)<script[^>]*application/ld\+json[^>]*>(.{0,300})`).FindAllStringSubmatch(content, 3) {
		fmt.Printf("   ld+json[%d]: %s\n", i, strings.Join(strings.Fields(m[1]), " "))
	}

	out := "probe-" + regexp.MustCompile(`[^a-zA-Z0-9]+`).ReplaceAllString(target, "-") + ".html"
	if err := os.WriteFile(out, []byte(content), 0644); err == nil {
		fmt.Println("rendered html written to", out)
	}
}
