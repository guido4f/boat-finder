package robotstxt

import (
	"strings"
	"testing"
)

func TestIsAllowed(t *testing.T) {
	const robots = `
User-agent: Amazonbot
Disallow: /

User-agent: *
User-agent: SomethingElse
Disallow: /*order=*
Disallow: /*search?*   # results
Disallow: /private/
Disallow: /*.pdf$
Allow: /private/open/

User-agent: OtherBot
Disallow: /category/
`
	data, err := NewParser("BoatFinder/1.0").parse(strings.NewReader(robots))
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{
		"/":                              true,
		"/search?boat_type=sail&page=2":  false,
		"/x?a=1&order=created_at_desc":   false,
		"/category/sail-for-sale?page=2": true,
		"/private/a":                     false,
		"/private/open/a":                true,
		"/boats/brochure.pdf":            false,
		"/boats/brochure.pdf?view=1":     true,
		"/boats/private/":                true,
	} {
		if got := data.IsAllowed(path); got != want {
			t.Errorf("IsAllowed(%q) = %v, want %v", path, got, want)
		}
	}
}
