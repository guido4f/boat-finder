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
	config      *config.NotificationConfig
	logger      *log.Logger
	emailSender *notifier.EmailNotifier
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

	n := &Notifier{
		config:      cfg,
		logger:      logger,
		emailSender: emailSender,
	}

	// Say so up front. A run that finds new boats and silently mails nobody is
	// indistinguishable from a broken mailer unless this is on the record.
	if emailSender == nil {
		n.Log("⚠️  Email notifications are DISABLED (notification.email_enabled is false); nothing will be emailed")
	} else {
		n.Log(fmt.Sprintf("ℹ️  Email notifications enabled, sending to %s via %s:%d",
			cfg.EmailRecipient, cfg.SMTPHost, cfg.SMTPPort))
	}

	return n, nil
}

// NotifyNewListings emails the given listings and reports whether they were
// delivered. Only a delivered email counts: the caller records these boats as
// notified on true, so a failed send leaves them to be retried next run.
func (n *Notifier) NotifyNewListings(listings []*models.Listing) bool {
	if len(listings) == 0 {
		n.Log("No new listings found")
		return true
	}

	n.Log("========================================")
	n.Log(fmt.Sprintf("🚢 FOUND %d NEW BOAT LISTING(S)!", len(listings)))
	n.Log("========================================")

	delivered := false
	if n.emailSender == nil {
		n.Log(fmt.Sprintf("⚠️  %d new listing(s) found but email is disabled, so none were sent", len(listings)))
	} else if err := n.emailSender.SendNewListings(listings); err != nil {
		n.Log(fmt.Sprintf("❌ Failed to send email notification (will retry next run): %v", err))
	} else {
		n.Log(fmt.Sprintf("✅ Email notification sent to %s", n.config.EmailRecipient))
		delivered = true
	}

	n.logListings(listings)
	return delivered
}

// NotifyDigest sends a digest of every listing currently available, rather than
// only the ones seen for the first time. A non-zero window means the digest was
// narrowed to listings first seen within that period.
func (n *Notifier) NotifyDigest(listings []*models.Listing, window time.Duration) {
	if len(listings) == 0 {
		n.Log("No available listings match the search criteria")
		return
	}

	n.Log("========================================")
	if window > 0 {
		n.Log(fmt.Sprintf("⛵ %d BOAT(S) FIRST SEEN IN THE LAST %s", len(listings), notifier.FormatWindow(window)))
	} else {
		n.Log(fmt.Sprintf("⛵ %d BOAT(S) CURRENTLY AVAILABLE", len(listings)))
	}
	n.Log("========================================")

	if n.emailSender == nil {
		n.Log(fmt.Sprintf("⚠️  %d listing(s) in the digest but email is disabled, so none were sent", len(listings)))
	} else if err := n.emailSender.SendDigest(listings, window); err != nil {
		n.Log(fmt.Sprintf("❌ Failed to send digest email: %v", err))
	} else {
		n.Log(fmt.Sprintf("✅ Digest email sent to %s", n.config.EmailRecipient))
	}

	n.logListings(listings)
}

// logListings writes the detail block for each listing to the log
func (n *Notifier) logListings(listings []*models.Listing) {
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
	n.Log("========================================")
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
