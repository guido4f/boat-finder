// Command web serves a read-only search page over the scraped listings.
package main

import (
	"bytes"
	_ "embed"
	"flag"
	"fmt"
	"html/template"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"boat-finder/internal/config"
	"boat-finder/internal/database"
)

var version = "dev"

//go:embed page.html
var pageHTML string

const (
	pageSize = 50
	cacheFor = time.Minute
)

type server struct {
	db     *database.DB
	page   *template.Template
	preset template.URL

	mu       sync.Mutex
	boats    []*boat
	loadedAt time.Time
}

// load returns the active listings, re-reading them at most once a minute.
func (s *server) load() ([]*boat, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.boats != nil && time.Since(s.loadedAt) < cacheFor {
		return s.boats, nil
	}
	listings, err := s.db.GetAllActiveListings()
	if err != nil {
		return nil, err
	}
	boats := make([]*boat, 0, len(listings))
	for _, l := range listings {
		boats = append(boats, newBoat(l))
	}
	markOld(boats)
	boats = groupBoats(boats)
	s.boats, s.loadedAt = boats, time.Now()
	return boats, nil
}

type pageData struct {
	F                   filter
	Boats               []*boat
	Boat                *boat // set on the detail page
	Total, Found        int
	Omitted             int
	Page, Pages         int
	Sources             []string
	Prev, Next, ShowAll template.URL
	Preset              template.URL
}

func (s *server) search(w http.ResponseWriter, r *http.Request) {
	boats, err := s.load()
	if err != nil {
		s.fail(w, err)
		return
	}
	q := r.URL.Query()
	f := parseFilter(q)
	found, omitted := search(boats, f, time.Now())

	pages := max(1, (len(found)+pageSize-1)/pageSize)
	page, _ := strconv.Atoi(q.Get("page"))
	page = min(max(page, 1), pages)
	start := (page - 1) * pageSize

	total := 0
	for _, b := range boats {
		if f.Old || !b.Old {
			total++
		}
	}

	d := pageData{
		F: f, Total: total, Found: len(found), Omitted: omitted,
		Boats: found[start:min(start+pageSize, len(found))],
		Page:  page, Pages: pages, Sources: sources(boats), Preset: s.preset,
		ShowAll: link(q, "unknown", "1"),
	}
	if page > 1 {
		d.Prev = link(q, "page", strconv.Itoa(page-1))
	}
	if page < pages {
		d.Next = link(q, "page", strconv.Itoa(page+1))
	}
	s.render(w, d)
}

func (s *server) detail(w http.ResponseWriter, r *http.Request) {
	boats, err := s.load()
	if err != nil {
		s.fail(w, err)
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	for _, b := range boats {
		for _, l := range b.Adverts {
			if l.ID == id {
				s.render(w, pageData{Boat: b})
				return
			}
		}
	}
	http.Error(w, "That boat is no longer listed.", http.StatusNotFound)
}

func (s *server) render(w http.ResponseWriter, d pageData) {
	var buf bytes.Buffer
	if err := s.page.Execute(&buf, d); err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Write(buf.Bytes())
}

func (s *server) fail(w http.ResponseWriter, err error) {
	log.Printf("Error: %v", err)
	http.Error(w, "Could not read the listings. See the server log.", http.StatusInternalServerError)
}

// link returns the current search with one parameter changed. Changing anything
// but the page returns to the first page.
func link(q url.Values, key, value string) template.URL {
	next := url.Values{}
	for k, v := range q {
		if len(v) > 0 && v[0] != "" && k != "page" {
			next.Set(k, v[0])
		}
	}
	next.Set(key, value)
	return template.URL("/?" + next.Encode())
}

func sources(boats []*boat) []string {
	seen := map[string]bool{}
	var names []string
	for _, b := range boats {
		for _, l := range b.Adverts {
			if !seen[l.Source] {
				seen[l.Source] = true
				names = append(names, l.Source)
			}
		}
	}
	sort.Strings(names)
	return names
}

// emailPreset links to a search equivalent to the daily email's criteria. Like
// the email, it keeps boats whose advert leaves a value out.
func emailPreset(c config.SearchConfig) template.URL {
	q := url.Values{"unknown": {"1"}}
	set := func(key string, n float64) {
		if n > 0 {
			q.Set(key, strconv.FormatFloat(n, 'f', -1, 64))
		}
	}
	if c.BoatType != "" {
		q.Set("type", c.BoatType)
	}
	set("minlength", c.MinLengthFt)
	set("maxprice", float64(c.MaxPrice))
	set("maxdraft", c.MaxDraft)
	set("minyear", float64(c.MinYear))
	set("maxyear", float64(c.MaxYear))
	return template.URL("/?" + q.Encode())
}

func thousands(n float64) string {
	s := strconv.FormatInt(int64(math.Round(n)), 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

var funcs = template.FuncMap{
	"price": func(b *boat) string {
		if b.Price == nil || *b.Price < minPlausiblePrice {
			return "Price not stated"
		}
		symbol, ok := map[string]string{"GBP": "£", "EUR": "€", "USD": "$"}[b.Currency]
		if !ok {
			symbol = b.Currency + " "
		}
		return symbol + thousands(*b.Price)
	},
	"approx": func(b *boat) string {
		if b.GBP == 0 || b.Currency == "GBP" {
			return ""
		}
		return "about £" + thousands(math.Round(b.GBP/100)*100)
	},
	"feet":   func(n float64) string { return fmt.Sprintf("%.0f ft (%.1f m)", n, n*0.3048) },
	"metres": func(n *float64) string { return strconv.FormatFloat(*n, 'f', -1, 64) + " m" },
	"km":     func(n *float64) string { return thousands(*n) + " km away" },
	"num": func(n float64) string {
		if n == 0 {
			return ""
		}
		return strconv.FormatFloat(n, 'f', -1, 64)
	},
	"date": func(t time.Time) string { return t.Format("2 Jan 2006") },
	"place": func(b *boat) string {
		if p := strings.Join(strings.Fields(b.Location), " "); p != "" {
			return p
		}
		return strings.Join(strings.Fields(b.Country), " ")
	},
}

func readOnly(conn string) string {
	const option = "default_transaction_read_only"
	if !strings.Contains(conn, "://") {
		return conn + " " + option + "=on"
	}
	if strings.Contains(conn, "?") {
		return conn + "&" + option + "=on"
	}
	return conn + "?" + option + "=on"
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.search)
	mux.HandleFunc("GET /boat/{id}", s.detail)
	return mux
}

func main() {
	configPath := flag.String("config", "config.json", "Path to configuration file")
	addr := flag.String("addr", "0.0.0.0:8090", "IPv4 address to listen on")
	showVersion := flag.Bool("version", false, "Show version information")
	flag.Parse()
	if *showVersion {
		fmt.Printf("Boat Finder Web v%s\n", version)
		return
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}
	db, err := database.New(readOnly(cfg.Database.ConnString))
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	s := &server{
		db:     db,
		page:   template.Must(template.New("page").Funcs(funcs).Parse(pageHTML)),
		preset: emailPreset(cfg.Search),
	}
	srv := &http.Server{
		Handler:           s.routes(),
		ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute,
	}
	// IPv4 only, and it has to be "tcp4": with "tcp", Go also listens on IPv6 for
	// 0.0.0.0, and this machine's IPv6 addresses are public.
	listener, err := net.Listen("tcp4", *addr)
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}
	log.Printf("Boat Finder Web v%s listening on http://%s", version, *addr)
	log.Fatal(srv.Serve(listener))
}
