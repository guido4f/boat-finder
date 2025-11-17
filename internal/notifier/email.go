package notifier

import (
	"crypto/tls"
	"fmt"
	"log"
	"net/smtp"
	"sort"
	"strings"
	"time"

	"boat-finder/internal/config"
	"boat-finder/internal/models"
)

// loginAuth implements LOGIN authentication
type loginAuth struct {
	username, password string
}

func LoginAuth(username, password string) smtp.Auth {
	return &loginAuth{username, password}
}

func (a *loginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	return "LOGIN", []byte{}, nil
}

func (a *loginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if more {
		switch string(fromServer) {
		case "Username:":
			return []byte(a.username), nil
		case "Password:":
			return []byte(a.password), nil
		default:
			return nil, fmt.Errorf("unexpected server challenge")
		}
	}
	return nil, nil
}

// EmailNotifier sends email notifications for new listings
type EmailNotifier struct {
	config *config.NotificationConfig
}

// NewEmailNotifier creates a new email notifier
func NewEmailNotifier(cfg *config.NotificationConfig) *EmailNotifier {
	return &EmailNotifier{
		config: cfg,
	}
}

// SendNewListings sends an email with new boat listings
func (en *EmailNotifier) SendNewListings(listings []*models.Listing) error {
	if !en.config.EmailEnabled {
		log.Println("Email notifications disabled, skipping")
		return nil
	}

	if len(listings) == 0 {
		log.Println("No new listings to send")
		return nil
	}

	subject := fmt.Sprintf("🚤 %d New Boat Listing(s) Found - %s", len(listings), time.Now().Format("Jan 02, 2006"))
	body := en.formatListings(listings)

	return en.sendEmail(subject, body)
}

// formatListings creates HTML email body with boat listings
func (en *EmailNotifier) formatListings(listings []*models.Listing) string {
	// Sort listings: closest first (by distance), then undefined alphabetically by title
	sort.Slice(listings, func(i, j int) bool {
		// If both have distance, sort by distance (ascending)
		if listings[i].DistanceKm != nil && listings[j].DistanceKm != nil {
			return *listings[i].DistanceKm < *listings[j].DistanceKm
		}
		// If only i has distance, it comes first
		if listings[i].DistanceKm != nil {
			return true
		}
		// If only j has distance, it comes first
		if listings[j].DistanceKm != nil {
			return false
		}
		// Both have no distance - sort alphabetically by title
		return strings.ToLower(listings[i].Title) < strings.ToLower(listings[j].Title)
	})

	var sb strings.Builder

	// HTML header
	sb.WriteString(`<!DOCTYPE html>
<html>
<head>
<style>
body { font-family: Arial, sans-serif; line-height: 1.6; color: #333; }
.container { max-width: 800px; margin: 0 auto; padding: 20px; }
.header { background-color: #2c3e50; color: white; padding: 20px; border-radius: 5px; margin-bottom: 20px; }
.listing { background-color: #f8f9fa; border-left: 4px solid #3498db; padding: 15px; margin-bottom: 20px; border-radius: 3px; }
.listing-title { font-size: 18px; font-weight: bold; color: #2c3e50; margin-bottom: 10px; }
.listing-detail { margin: 5px 0; }
.label { font-weight: bold; color: #555; }
.price { font-size: 20px; color: #27ae60; font-weight: bold; }
.distance { font-size: 14px; color: #e67e22; font-weight: bold; }
.button { display: inline-block; padding: 10px 20px; background-color: #3498db; color: white; text-decoration: none; border-radius: 3px; margin-top: 10px; margin-right: 10px; }
.footer { margin-top: 30px; padding-top: 20px; border-top: 1px solid #ddd; color: #777; font-size: 12px; }
</style>
</head>
<body>
<div class="container">
<div class="header">
<h1>🚤 New Boat Listings Found</h1>
<p>Found ` + fmt.Sprintf("%d", len(listings)) + ` new boat(s) matching your search criteria</p>
</div>
`)

	// Add each listing
	for i, listing := range listings {
		sb.WriteString(fmt.Sprintf(`
<div class="listing">
<div class="listing-title">%d. %s</div>
`, i+1, listing.Title))

		if listing.Year > 0 {
			sb.WriteString(fmt.Sprintf(`<div class="listing-detail"><span class="label">Year:</span> %d</div>`, listing.Year))
		}

		if listing.Price != nil && *listing.Price > 0 {
			sb.WriteString(fmt.Sprintf(`<div class="listing-detail"><span class="price">%s %.0f</span></div>`, listing.Currency, *listing.Price))
		}

		if listing.Location != "" {
			sb.WriteString(fmt.Sprintf(`<div class="listing-detail"><span class="label">Location:</span> %s`, listing.Location))

			// Add distance from Swanage if available
			if listing.DistanceKm != nil {
				sb.WriteString(fmt.Sprintf(` <span class="distance">(%.0f km from Swanage)</span>`, *listing.DistanceKm))
			}
			sb.WriteString(`</div>`)
		}

		if listing.KeelType != "" {
			sb.WriteString(fmt.Sprintf(`<div class="listing-detail"><span class="label">Keel:</span> %s</div>`, listing.KeelType))
		}

		if listing.DraftM != nil {
			sb.WriteString(fmt.Sprintf(`<div class="listing-detail"><span class="label">Draft:</span> %.2fm</div>`, *listing.DraftM))
		}

		if listing.Broker != "" {
			sb.WriteString(fmt.Sprintf(`<div class="listing-detail"><span class="label">Broker:</span> %s</div>`, listing.Broker))
		}

		// Description (truncated)
		if listing.Description != "" {
			description := listing.Description
			if len(description) > 200 {
				description = description[:200] + "..."
			}
			sb.WriteString(fmt.Sprintf(`<div class="listing-detail" style="margin-top: 10px;">%s</div>`, description))
		}

		// View listing button
		sb.WriteString(fmt.Sprintf(`<a href="%s" class="button">View Listing</a>`, listing.URL))

		// Add map link if coordinates available
		if listing.Latitude != nil && listing.Longitude != nil {
			mapURL := fmt.Sprintf("https://www.google.com/maps?q=%.6f,%.6f", *listing.Latitude, *listing.Longitude)
			sb.WriteString(fmt.Sprintf(`<a href="%s" class="button" style="background-color: #e67e22;">View on Map</a>`, mapURL))
		}
		sb.WriteString(fmt.Sprintf(`<div class="listing-detail" style="margin-top: 10px; font-size: 11px; color: #999;">Source: %s | First seen: %s</div>`,
			strings.ToUpper(listing.Source), listing.FirstSeen.Format("Jan 02, 2006 15:04")))

		sb.WriteString(`</div>`)
	}

	// HTML footer
	sb.WriteString(`
<div class="footer">
<p>This is an automated notification from Boat Finder.</p>
<p>Generated at ` + time.Now().Format("Monday, January 2, 2006 at 15:04 MST") + `</p>
</div>
</div>
</body>
</html>`)

	return sb.String()
}

// sendEmail sends an email using SMTP
func (en *EmailNotifier) sendEmail(subject, htmlBody string) error {
	from := en.config.SMTPFrom
	to := en.config.EmailRecipient

	// Build message
	headers := make(map[string]string)
	headers["From"] = from
	headers["To"] = to
	headers["Subject"] = subject
	headers["MIME-Version"] = "1.0"
	headers["Content-Type"] = "text/html; charset=UTF-8"
	headers["Date"] = time.Now().Format(time.RFC1123Z)

	message := ""
	for k, v := range headers {
		message += fmt.Sprintf("%s: %s\r\n", k, v)
	}
	message += "\r\n" + htmlBody

	// SMTP authentication - use LOGIN auth instead of PLAIN
	auth := LoginAuth(en.config.SMTPUsername, en.config.SMTPPassword)

	// Connect to server
	addr := fmt.Sprintf("%s:%d", en.config.SMTPHost, en.config.SMTPPort)

	// Use STARTTLS if enabled
	if en.config.SMTPUseSTARTTLS {
		return en.sendEmailSTARTTLS(addr, auth, from, []string{to}, []byte(message))
	}

	// Use TLS if enabled
	if en.config.SMTPUseTLS {
		return en.sendEmailTLS(addr, auth, from, []string{to}, []byte(message))
	}

	// Send without TLS
	return smtp.SendMail(addr, auth, from, []string{to}, []byte(message))
}

// sendEmailTLS sends email using TLS/SSL
func (en *EmailNotifier) sendEmailTLS(addr string, auth smtp.Auth, from string, to []string, msg []byte) error {
	// TLS config
	tlsConfig := &tls.Config{
		ServerName: en.config.SMTPHost,
	}

	// Connect with TLS
	conn, err := tls.Dial("tcp", addr, tlsConfig)
	if err != nil {
		return fmt.Errorf("failed to connect to SMTP server: %w", err)
	}
	defer conn.Close()

	// Create SMTP client
	client, err := smtp.NewClient(conn, en.config.SMTPHost)
	if err != nil {
		return fmt.Errorf("failed to create SMTP client: %w", err)
	}
	defer client.Quit()

	// Auth
	if auth != nil {
		if err = client.Auth(auth); err != nil {
			return fmt.Errorf("SMTP authentication failed: %w", err)
		}
	}

	// Set sender
	if err = client.Mail(from); err != nil {
		return fmt.Errorf("failed to set sender: %w", err)
	}

	// Set recipients
	for _, addr := range to {
		if err = client.Rcpt(addr); err != nil {
			return fmt.Errorf("failed to set recipient: %w", err)
		}
	}

	// Send message body
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("failed to send DATA command: %w", err)
	}

	_, err = w.Write(msg)
	if err != nil {
		return fmt.Errorf("failed to write message: %w", err)
	}

	err = w.Close()
	if err != nil {
		return fmt.Errorf("failed to close message writer: %w", err)
	}

	log.Printf("Email sent successfully to %s", to)
	return nil
}

// sendEmailSTARTTLS sends email using STARTTLS
func (en *EmailNotifier) sendEmailSTARTTLS(addr string, auth smtp.Auth, from string, to []string, msg []byte) error {
	// Connect to SMTP server
	client, err := smtp.Dial(addr)
	if err != nil {
		return fmt.Errorf("failed to connect to SMTP server: %w", err)
	}
	defer client.Quit()

	// Send EHLO
	if err = client.Hello(en.config.SMTPHost); err != nil {
		return fmt.Errorf("failed to send EHLO: %w", err)
	}

	// Start TLS
	tlsConfig := &tls.Config{
		ServerName: en.config.SMTPHost,
	}
	if err = client.StartTLS(tlsConfig); err != nil {
		return fmt.Errorf("failed to start TLS: %w", err)
	}

	// Authenticate
	if auth != nil {
		if err = client.Auth(auth); err != nil {
			return fmt.Errorf("SMTP authentication failed: %w", err)
		}
	}

	// Set sender
	if err = client.Mail(from); err != nil {
		return fmt.Errorf("failed to set sender: %w", err)
	}

	// Set recipients
	for _, addr := range to {
		if err = client.Rcpt(addr); err != nil {
			return fmt.Errorf("failed to set recipient: %w", err)
		}
	}

	// Send message body
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("failed to send DATA command: %w", err)
	}

	_, err = w.Write(msg)
	if err != nil {
		return fmt.Errorf("failed to write message: %w", err)
	}

	err = w.Close()
	if err != nil {
		return fmt.Errorf("failed to close message writer: %w", err)
	}

	log.Printf("Email sent successfully to %s via STARTTLS", to)
	return nil
}
