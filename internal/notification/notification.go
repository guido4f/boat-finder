package notification

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"boat-finder/internal/config"
	"boat-finder/internal/models"
	"boat-finder/internal/notifier"
)

// Notifier handles notifications for new listings
type Notifier struct {
	config       *config.NotificationConfig
	logger       *log.Logger
	emailSender  *notifier.EmailNotifier
}

// New creates a new notifier
func New(cfg *config.NotificationConfig) (*Notifier, error) {
	var logger *log.Logger

	if cfg.LogFile != "" {
		// Create log directory if it doesn't exist
		dir := filepath.Dir(cfg.LogFile)
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create log directory: %w", err)
		}

		// Open log file
		file, err := os.OpenFile(cfg.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			return nil, fmt.Errorf("failed to open log file: %w", err)
		}

		logger = log.New(file, "", log.LstdFlags)
	} else {
		logger = log.New(os.Stdout, "", log.LstdFlags)
	}

	// Initialize email notifier if enabled
	var emailSender *notifier.EmailNotifier
	if cfg.EmailEnabled {
		emailSender = notifier.NewEmailNotifier(cfg)
	}

	return &Notifier{
		config:      cfg,
		logger:      logger,
		emailSender: emailSender,
	}, nil
}

// NotifyNewListings sends notifications for new listings
func (n *Notifier) NotifyNewListings(listings []*models.Listing) {
	if len(listings) == 0 {
		n.Log("No new listings found")
		return
	}

	n.Log(fmt.Sprintf("========================================"))
	n.Log(fmt.Sprintf("🚢 FOUND %d NEW BOAT LISTING(S)!", len(listings)))
	n.Log(fmt.Sprintf("========================================"))

	// Send email notification if enabled
	if n.emailSender != nil {
		if err := n.emailSender.SendNewListings(listings); err != nil {
			n.Log(fmt.Sprintf("❌ Failed to send email notification: %v", err))
		} else {
			n.Log(fmt.Sprintf("✅ Email notification sent to %s", n.config.EmailRecipient))
		}
	}

	for i, listing := range listings {
		n.Log("")
		n.Log(fmt.Sprintf("📍 Listing #%d", i+1))
		n.Log(fmt.Sprintf("   Source: %s", strings.ToUpper(listing.Source)))
		n.Log(fmt.Sprintf("   Title: %s", listing.Title))

		if listing.Year > 0 {
			n.Log(fmt.Sprintf("   Year: %d", listing.Year))
		}

		if listing.Price != nil {
			n.Log(fmt.Sprintf("   Price: %.2f %s", *listing.Price, listing.Currency))
		}

		if listing.Location != "" {
			n.Log(fmt.Sprintf("   Location: %s", listing.Location))
		}

		if listing.DraftM != nil {
			n.Log(fmt.Sprintf("   Draft: %.2f m", *listing.DraftM))
		} else if listing.DraftFt != nil {
			n.Log(fmt.Sprintf("   Draft: %.2f ft", *listing.DraftFt))
		}

		if listing.KeelType != "" {
			n.Log(fmt.Sprintf("   Keel Type: %s", listing.KeelType))
		}

		if listing.Broker != "" {
			n.Log(fmt.Sprintf("   Broker: %s", listing.Broker))
		}

		if listing.Contact != "" {
			n.Log(fmt.Sprintf("   Contact: %s", listing.Contact))
		}

		n.Log(fmt.Sprintf("   URL: %s", listing.URL))
		n.Log(fmt.Sprintf("   First Seen: %s", listing.FirstSeen.Format(time.RFC1123)))

		if n.config.Verbose && listing.Description != "" {
			desc := listing.Description
			if len(desc) > 200 {
				desc = desc[:200] + "..."
			}
			n.Log(fmt.Sprintf("   Description: %s", desc))
		}

		n.Log(fmt.Sprintf("   ----------------------------------------"))
	}

	n.Log("")
	n.Log(fmt.Sprintf("========================================"))
}

// NotifyStats sends notification about scraping statistics
func (n *Notifier) NotifyStats(stats map[string]interface{}) {
	n.Log("")
	n.Log("=== Scraping Statistics ===")

	for key, value := range stats {
		n.Log(fmt.Sprintf("  %s: %v", key, value))
	}

	n.Log("===========================")
	n.Log("")
}

// NotifyError sends error notifications
func (n *Notifier) NotifyError(context string, err error) {
	n.Log(fmt.Sprintf("❌ ERROR [%s]: %v", context, err))
}

// NotifyInfo sends informational notifications
func (n *Notifier) NotifyInfo(message string) {
	n.Log(fmt.Sprintf("ℹ️  %s", message))
}

// NotifySuccess sends success notifications
func (n *Notifier) NotifySuccess(message string) {
	n.Log(fmt.Sprintf("✅ %s", message))
}

// Log writes a message to the log
func (n *Notifier) Log(message string) {
	n.logger.Println(message)

	// Also print to stdout if verbose
	if n.config.Verbose {
		fmt.Println(message)
	}
}

// FormatListingSummary creates a formatted summary of a listing
func FormatListingSummary(listing *models.Listing) string {
	var parts []string

	parts = append(parts, fmt.Sprintf("Source: %s", listing.Source))
	parts = append(parts, fmt.Sprintf("Title: %s", listing.Title))

	if listing.Year > 0 {
		parts = append(parts, fmt.Sprintf("Year: %d", listing.Year))
	}

	if listing.Price != nil {
		parts = append(parts, fmt.Sprintf("Price: %.2f %s", *listing.Price, listing.Currency))
	}

	if listing.Location != "" {
		parts = append(parts, fmt.Sprintf("Location: %s", listing.Location))
	}

	if listing.KeelType != "" {
		parts = append(parts, fmt.Sprintf("Keel: %s", listing.KeelType))
	}

	if listing.DraftM != nil {
		parts = append(parts, fmt.Sprintf("Draft: %.2f m", *listing.DraftM))
	} else if listing.DraftFt != nil {
		parts = append(parts, fmt.Sprintf("Draft: %.2f ft", *listing.DraftFt))
	}

	parts = append(parts, fmt.Sprintf("URL: %s", listing.URL))

	return strings.Join(parts, "\n")
}
