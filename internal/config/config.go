package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config holds the application configuration
type Config struct {
	Database     DatabaseConfig     `json:"database"`
	Scraper      ScraperConfig      `json:"scraper"`
	Notification NotificationConfig `json:"notification"`
	Search       SearchConfig       `json:"search"`
}

// DatabaseConfig holds database settings
type DatabaseConfig struct {
	Path       string `json:"path"`        // Legacy SQLite path (deprecated)
	ConnString string `json:"conn_string"` // PostgreSQL connection string
}

// ScraperConfig holds scraper settings
type ScraperConfig struct {
	UserAgent       string   `json:"user_agent"`
	RateLimit       int      `json:"rate_limit"` // requests per minute
	Timeout         int      `json:"timeout"`    // seconds
	MaxRetries      int      `json:"max_retries"`
	EnabledSites    []string `json:"enabled_sites"` // which sites to scrape
	RespectRobots   bool     `json:"respect_robots"`
	ConcurrentSites int      `json:"concurrent_sites"` // max concurrent site scrapers
}

// NotificationConfig holds notification settings
type NotificationConfig struct {
	LogFile         string `json:"log_file"`
	Verbose         bool   `json:"verbose"`
	EmailEnabled    bool   `json:"email_enabled"`
	EmailRecipient  string `json:"email_recipient"`
	SMTPHost        string `json:"smtp_host"`
	SMTPPort        int    `json:"smtp_port"`
	SMTPUsername    string `json:"smtp_username"`
	SMTPPassword    string `json:"smtp_password"`
	SMTPFrom        string `json:"smtp_from"`
	SMTPUseTLS      bool   `json:"smtp_use_tls"`
	SMTPUseSTARTTLS bool   `json:"smtp_use_starttls"`
}

// SearchConfig holds search criteria
type SearchConfig struct {
	Models      []string `json:"models"`
	BoatType    string   `json:"boat_type"` // "sail", "motor", or "" for both
	MinLengthFt float64  `json:"min_length_ft"`
	MaxPrice    int      `json:"max_price"` // GBP
	KeelTypes   []string `json:"keel_types"`
	MaxDraft    float64  `json:"max_draft"` // meters
	MinYear     int      `json:"min_year"`
	MaxYear     int      `json:"max_year"`
}

// Load loads configuration from file and environment variables
func Load(configPath string) (*Config, error) {
	// Default configuration
	config := &Config{
		Database: DatabaseConfig{
			Path:       getEnv("DB_PATH", "data/listings.db"),
			ConnString: getEnv("DB_CONN_STRING", "host=localhost port=5432 user=boat_finder password=boat_finder_pass dbname=boat_finder sslmode=disable"),
		},
		Scraper: ScraperConfig{
			// Named plainly, in the "Mozilla/5.0 (compatible; <bot>)" form that
			// crawlers have always used. Several brokers sit behind a firewall
			// that answers 403 to any agent string without that prefix - even
			// for robots.txt, so its rules cannot be read either - and then
			// serves the same pages happily once it recognises the shape.
			UserAgent:       getEnv("USER_AGENT", "Mozilla/5.0 (compatible; BoatFinder/1.0; boat listing monitor)"),
			RateLimit:       getEnvAsInt("RATE_LIMIT", 60),
			Timeout:         getEnvAsInt("TIMEOUT", 30),
			MaxRetries:      getEnvAsInt("MAX_RETRIES", 3),
			EnabledSites:    getEnvAsSlice("ENABLED_SITES", []string{"yachtworld", "apolloduck", "boats.com", "networkyachtbrokers", "moodyowners", "westerlyowners", "southerlybrokerage", "hallbergrassyowners", "beneteauowners", "hanseowners", "jeanneauowners", "vividbluemarine", "clarkeandcarter", "parkeradams", "clippermarine", "plymouthyachtsales", "peterkeatsboats", "boatshed", "itchenorbrokerage", "ancasta", "harbouryachts", "yachtsnet", "boatpoint", "rightboat", "rbsmarine", "davidmorrisboats", "seakers", "theyachtmarket", "berthon", "burtonwaters", "inspirationmarine", "watersideboatsales", "abya"}),
			RespectRobots:   getEnvAsBool("RESPECT_ROBOTS", true),
			ConcurrentSites: getEnvAsInt("CONCURRENT_SITES", 8),
		},
		Notification: NotificationConfig{
			LogFile:        getEnv("LOG_FILE", "logs/scraper.log"),
			Verbose:        getEnvAsBool("VERBOSE", true),
			EmailEnabled:   getEnvAsBool("EMAIL_ENABLED", false),
			EmailRecipient: getEnv("EMAIL_RECIPIENT", ""),
		},
		Search: SearchConfig{
			Models:      getEnvAsSlice("SEARCH_MODELS", []string{}),
			BoatType:    getEnv("BOAT_TYPE", "sail"),
			MinLengthFt: getEnvAsFloat("MIN_LENGTH_FT", 35),
			MaxPrice:    getEnvAsInt("MAX_PRICE", 130000),
			KeelTypes:   getEnvAsSlice("SEARCH_KEEL_TYPES", []string{}),
			MaxDraft:    getEnvAsFloat("MAX_DRAFT", 0),
			MinYear:     getEnvAsInt("MIN_YEAR", 0),
			MaxYear:     getEnvAsInt("MAX_YEAR", 0),
		},
	}

	// If config file exists, load and merge with defaults
	if configPath != "" {
		if _, err := os.Stat(configPath); err == nil {
			file, err := os.ReadFile(configPath)
			if err != nil {
				return nil, fmt.Errorf("failed to read config file: %w", err)
			}

			if err := json.Unmarshal(file, config); err != nil {
				return nil, fmt.Errorf("failed to parse config file: %w", err)
			}
		}
	}

	return config, nil
}

// Helper functions for environment variables
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvAsInt(key string, defaultValue int) int {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue
	}
	value, err := strconv.Atoi(valueStr)
	if err != nil {
		return defaultValue
	}
	return value
}

func getEnvAsFloat(key string, defaultValue float64) float64 {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue
	}
	value, err := strconv.ParseFloat(valueStr, 64)
	if err != nil {
		return defaultValue
	}
	return value
}

func getEnvAsBool(key string, defaultValue bool) bool {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue
	}
	value, err := strconv.ParseBool(valueStr)
	if err != nil {
		return defaultValue
	}
	return value
}

func getEnvAsSlice(key string, defaultValue []string) []string {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue
	}
	return strings.Split(valueStr, ",")
}
