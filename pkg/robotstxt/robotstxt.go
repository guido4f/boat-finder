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
	userAgent       string
	disallowedPaths []string
	allowedPaths    []string
	crawlDelay      time.Duration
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
	inRules := false // a run of user-agent lines shares the rules after it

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
		value, _, _ := strings.Cut(parts[1], "#")
		value = strings.TrimSpace(value)
		if field == "allow" || field == "disallow" || field == "crawl-delay" {
			inRules = true
		}

		switch field {
		case "user-agent":
			currentUserAgent = strings.ToLower(value)
			// Check if this section applies to us
			matches := currentUserAgent == "*" ||
				(currentUserAgent != "" && strings.Contains(strings.ToLower(p.userAgent), currentUserAgent))
			matchesOurAgent = matches || (matchesOurAgent && !inRules)
			inRules = false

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

// IsAllowed checks if a path (with its query) is allowed to be crawled. The
// longest matching rule decides, and an allow wins a tie, as in RFC 9309.
func (rd *RobotsData) IsAllowed(path string) bool {
	return longestMatch(rd.allowedPaths, path) >= longestMatch(rd.disallowedPaths, path)
}

// longestMatch is the length of the longest rule matching the path, or -1.
func longestMatch(rules []string, path string) int {
	longest := -1
	for _, rule := range rules {
		if len(rule) > longest && ruleMatches(rule, path) {
			longest = len(rule)
		}
	}
	return longest
}

// ruleMatches matches a path against a rule: a prefix, in which * stands for
// any characters and a final $ for the end of the path.
func ruleMatches(rule, path string) bool {
	rule, anchored := strings.CutSuffix(rule, "$")
	parts := strings.Split(rule, "*")
	if !strings.HasPrefix(path, parts[0]) {
		return false
	}
	rest := path[len(parts[0]):]
	for i, part := range parts[1:] {
		if anchored && i == len(parts)-2 {
			return strings.HasSuffix(rest, part)
		}
		at := strings.Index(rest, part)
		if at < 0 {
			return false
		}
		rest = rest[at+len(part):]
	}
	return !anchored || rest == ""
}

// GetCrawlDelay returns the crawl delay for this site
func (rd *RobotsData) GetCrawlDelay() time.Duration {
	return rd.crawlDelay
}
