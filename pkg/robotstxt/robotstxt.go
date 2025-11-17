package robotstxt

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// RobotsData holds parsed robots.txt data
type RobotsData struct {
	userAgent    string
	disallowedPaths []string
	allowedPaths    []string
	crawlDelay   time.Duration
}

// Parser handles robots.txt parsing
type Parser struct {
	userAgent string
	cache     map[string]*RobotsData
}

// NewParser creates a new robots.txt parser
func NewParser(userAgent string) *Parser {
	return &Parser{
		userAgent: userAgent,
		cache:     make(map[string]*RobotsData),
	}
}

// Fetch fetches and parses robots.txt for a given base URL
func (p *Parser) Fetch(baseURL string) (*RobotsData, error) {
	// Check cache
	if data, ok := p.cache[baseURL]; ok {
		return data, nil
	}

	robotsURL := strings.TrimRight(baseURL, "/") + "/robots.txt"

	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	resp, err := client.Get(robotsURL)
	if err != nil {
		// If robots.txt doesn't exist, allow everything
		data := &RobotsData{userAgent: p.userAgent}
		p.cache[baseURL] = data
		return data, nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// If robots.txt doesn't exist, allow everything
		data := &RobotsData{userAgent: p.userAgent}
		p.cache[baseURL] = data
		return data, nil
	}

	data, err := p.parse(resp.Body)
	if err != nil {
		return nil, err
	}

	p.cache[baseURL] = data
	return data, nil
}

// parse parses the robots.txt content
func (p *Parser) parse(r io.Reader) (*RobotsData, error) {
	data := &RobotsData{userAgent: p.userAgent}
	scanner := bufio.NewScanner(r)

	var currentUserAgent string
	matchesOurAgent := false

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Skip comments and empty lines
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Split into field and value
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}

		field := strings.ToLower(strings.TrimSpace(parts[0]))
		value := strings.TrimSpace(parts[1])

		switch field {
		case "user-agent":
			currentUserAgent = strings.ToLower(value)
			// Check if this section applies to us
			matchesOurAgent = currentUserAgent == "*" ||
				strings.Contains(strings.ToLower(p.userAgent), currentUserAgent)

		case "disallow":
			if matchesOurAgent && value != "" {
				data.disallowedPaths = append(data.disallowedPaths, value)
			}

		case "allow":
			if matchesOurAgent && value != "" {
				data.allowedPaths = append(data.allowedPaths, value)
			}

		case "crawl-delay":
			if matchesOurAgent {
				var delay float64
				fmt.Sscanf(value, "%f", &delay)
				data.crawlDelay = time.Duration(delay * float64(time.Second))
			}
		}
	}

	return data, scanner.Err()
}

// IsAllowed checks if a path is allowed to be crawled
func (rd *RobotsData) IsAllowed(path string) bool {
	// Check allowed paths first (they take precedence)
	for _, allowed := range rd.allowedPaths {
		if strings.HasPrefix(path, allowed) {
			return true
		}
	}

	// Check disallowed paths
	for _, disallowed := range rd.disallowedPaths {
		if strings.HasPrefix(path, disallowed) {
			return false
		}
	}

	// Default to allowed
	return true
}

// GetCrawlDelay returns the crawl delay for this site
func (rd *RobotsData) GetCrawlDelay() time.Duration {
	return rd.crawlDelay
}
