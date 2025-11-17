# Email Notifications

## Overview

The boat-finder scraper now sends HTML email notifications to `boats@fawke.co.uk` whenever new boat listings are discovered.

## Configuration

Email notifications are configured in `config.json`:

```json
"notification": {
  "log_file": "logs/scraper.log",
  "verbose": true,
  "email_enabled": true,
  "email_recipient": "boats@fawke.co.uk",
  "smtp_host": "mailc50.megamailservers.eu",
  "smtp_port": 465,
  "smtp_username": "james@fawke.co.uk",
  "smtp_password": "2l#1h@EhMZ^STZ%4",
  "smtp_from": "james@fawke.co.uk",
  "smtp_use_tls": true
}
```

### Settings

- **email_enabled**: Set to `true` to enable email notifications
- **email_recipient**: Email address to receive notifications
- **smtp_host**: SMTP server hostname
- **smtp_port**: SMTP port (465 for TLS/SSL, 587 for STARTTLS, 1025 for non-secure)
- **smtp_username**: SMTP authentication username
- **smtp_password**: SMTP authentication password
- **smtp_from**: Email address to use as sender
- **smtp_use_tls**: Use TLS/SSL encryption (recommended)

## Email Content

When new boat listings are found, an HTML-formatted email is sent containing:

### Email Header
- **Subject**: "🚤 X New Boat Listing(s) Found - [Date]"
- **From**: james@fawke.co.uk
- **To**: boats@fawke.co.uk

### Email Body
For each new listing, the email includes:

1. **Listing Title** - Boat name/model
2. **Year** - Year of manufacture (if available)
3. **Price** - Listed price in currency (if available)
4. **Location** - Where the boat is located (if available)
5. **Keel Type** - Type of keel (if available)
6. **Draft** - Draft in meters (if available)
7. **Broker** - Broker/seller name (if available)
8. **Description** - First 200 characters of description
9. **View Listing** - Button linking to the full listing
10. **Metadata** - Source and first seen timestamp

### Email Styling

The email uses HTML with professional styling:
- Clean, responsive design
- Easy-to-read typography
- Color-coded sections
- Prominent "View Listing" buttons
- Mobile-friendly layout

## How It Works

1. **Scraping**: The scraper runs and collects boat listings from enabled sites
2. **Database Check**: Each listing is checked against the database
3. **New Detection**: Listings not in the database or with `first_seen` after the last run are marked as "new"
4. **Email Trigger**: If new listings are found and email is enabled, an email is sent
5. **Logging**: Email send status is logged

## Notification Flow

```
Scrape Sites → Find Listings → Save to DB → Identify New Listings
                                                   ↓
                                    email_enabled = true?
                                                   ↓
                                              Send Email
                                                   ↓
                                    Log Success/Failure
```

## Testing

To test email notifications:

1. Run the scraper once:
   ```bash
   ./run.sh -once
   ```

2. Check logs for email status:
   ```bash
   tail -f logs/scraper.log | grep -i email
   ```

3. Expected log messages:
   - **Success**: "✅ Email notification sent to boats@fawke.co.uk"
   - **Failure**: "❌ Failed to send email notification: [error]"

## Troubleshooting

### No Email Received

1. **Check email_enabled**: Ensure it's set to `true` in config.json
2. **Check new listings**: No email is sent if no new listings are found
3. **Check logs**: Look for email-related errors in logs/scraper.log
4. **Check spam folder**: Email might be in spam/junk folder

### Authentication Errors

If you see SMTP authentication errors:
- Verify smtp_username and smtp_password are correct
- Verify smtp_host and smtp_port are correct (port 465 for TLS)
- Check if your email provider allows SMTP access

### Connection Errors

If you see connection errors:
- Verify smtp_host is reachable: `telnet mailc50.megamailservers.eu 465`
- Check firewall settings on the server
- Try with smtp_use_tls set to false (not recommended for production)

## Disabling Email Notifications

To disable email notifications without removing configuration:

```json
"notification": {
  "email_enabled": false,
  ...
}
```

## Security Notes

⚠️ **Important Security Considerations**:

1. **Password in Config**: The SMTP password is stored in plain text in config.json
   - Ensure config.json has restricted permissions: `chmod 600 config.json`
   - Do not commit config.json to version control

2. **TLS Encryption**: Always use TLS (`smtp_use_tls: true`) for production
   - Prevents credentials from being sent in clear text
   - Encrypts email content in transit

3. **Email Account**: Consider using a dedicated email account for automated notifications
   - Don't use your primary personal email account
   - Use app-specific passwords if supported by your email provider

## Future Enhancements

Potential improvements for the email notification system:

1. **HTML Templates**: External HTML template files for easier customization
2. **Email Attachments**: Option to attach CSV/JSON of listings
3. **Email Digest**: Daily/weekly digest instead of immediate notifications
4. **Multiple Recipients**: Send to multiple email addresses
5. **Email Filtering**: Only notify for specific boat models or price ranges
6. **Rich Content**: Include boat images in email (if available from listings)
