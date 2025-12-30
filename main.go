package main

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// MetabaseRawData describes the "raw_data" section from Metabase webhook
type MetabaseRawData struct {
	Cols []string        `json:"cols"`
	Rows [][]interface{} `json:"rows"`
}

// MetabasePayload describes the full incoming Metabase webhook payload
type MetabasePayload struct {
	Type             string `json:"type"`
	AlertID          any    `json:"alert_id"`
	AlertCreatorID   any    `json:"alert_creator_id"`
	AlertCreatorName string `json:"alert_creator_name"`
	Data             struct {
		Type         string          `json:"type"`
		QuestionID   any             `json:"question_id"`
		QuestionName string          `json:"question_name"`
		QuestionURL  string          `json:"question_url"`
		RawData      MetabaseRawData `json:"raw_data"`
	} `json:"data"`
	SentAt string `json:"sent_at"`
}

// loadEnv loads environment variables from .env file if it exists
func loadEnv() {
	_ = godotenv.Load()
}

// getEnv returns environment variable value or fallback if not set
func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

// buildVerticalAligned builds an aligned vertical key:value "table" from raw_data.
// It is intended for 1–3 rows and will be wrapped in a Slack code block.
func buildVerticalAligned(raw MetabaseRawData) string {
	if len(raw.Rows) == 0 || len(raw.Cols) == 0 {
		return ""
	}

	// Find max key length
	maxKeyLen := 0
	for _, col := range raw.Cols {
		if len(col) > maxKeyLen {
			maxKeyLen = len(col)
		}
	}

	var b strings.Builder

	for rowIdx, row := range raw.Rows {
		// If multiple rows, add a small header before each
		if len(raw.Rows) > 1 {
			b.WriteString(fmt.Sprintf("Row %d:\n", rowIdx+1))
		}

		for i, col := range raw.Cols {
			// Format value
			var val string
			if i < len(row) && row[i] != nil {
				switch v := row[i].(type) {
				case float64:
					// Format floats with 2 decimal places
					val = strconv.FormatFloat(v, 'f', 2, 64)
				default:
					val = fmt.Sprintf("%v", v)
				}
			} else {
				val = ""
			}

			// Aligned key + colon
			// Example: "User     : 8719.00"
			b.WriteString(fmt.Sprintf("%-*s : %s\n", maxKeyLen, col, val))
		}

		if rowIdx < len(raw.Rows)-1 {
			b.WriteString("\n")
		}
	}

	return b.String()
}

// buildAlignedTable builds a monospaced aligned table for Slack code block.
func buildAlignedTable(raw MetabaseRawData) string {
	if len(raw.Cols) == 0 || len(raw.Rows) == 0 {
		return ""
	}

	colCount := len(raw.Cols)
	widths := make([]int, colCount)

	// Initialize with header lengths
	for i, col := range raw.Cols {
		widths[i] = len(col)
	}

	// Compute max width for each column (headers + rows)
	for _, row := range raw.Rows {
		for i := 0; i < colCount; i++ {
			var val string
			if i < len(row) && row[i] != nil {
				switch v := row[i].(type) {
				case float64:
					val = strconv.FormatFloat(v, 'f', 2, 64)
				default:
					val = fmt.Sprintf("%v", v)
				}
			} else {
				val = ""
			}
			if len(val) > widths[i] {
				widths[i] = len(val)
			}
		}
	}

	var b strings.Builder

	// Header row
	for i, col := range raw.Cols {
		if i > 0 {
			b.WriteString("  ") // gap between columns
		}
		b.WriteString(fmt.Sprintf("%-*s", widths[i], col))
	}
	b.WriteString("\n")

	// Separator row
	for i := range raw.Cols {
		if i > 0 {
			b.WriteString("  ")
		}
		b.WriteString(strings.Repeat("-", widths[i]))
	}
	b.WriteString("\n")

	// Data rows
	for _, row := range raw.Rows {
		for i := 0; i < colCount; i++ {
			if i > 0 {
				b.WriteString("  ")
			}

			var val string
			if i < len(row) && row[i] != nil {
				switch v := row[i].(type) {
				case float64:
					val = strconv.FormatFloat(v, 'f', 2, 64)
				default:
					val = fmt.Sprintf("%v", v)
				}
			} else {
				val = ""
			}

			b.WriteString(fmt.Sprintf("%-*s", widths[i], val))
		}
		b.WriteString("\n")
	}

	return b.String()
}

// buildSlackPayload builds a Slack Incoming Webhook payload from Metabase payload
// with smart formatting:
// 0 rows  -> no raw_data block
// 1–3 rows -> vertical aligned key:value table in code block
// 4+ rows -> horizontal aligned table in code block
func buildSlackPayload(mp MetabasePayload) map[string]interface{} {
	header := "Metabase alert"
	if mp.Data.QuestionName != "" {
		header = fmt.Sprintf("Metabase alert: %s", mp.Data.QuestionName)
	}

	// Main info block
	lines := []string{}
	if mp.Type != "" {
		lines = append(lines, fmt.Sprintf("*Type:* `%s`", mp.Type))
	}
	if mp.Data.QuestionName != "" {
		lines = append(lines, fmt.Sprintf("*Question:* %s", mp.Data.QuestionName))
	}
	if mp.Data.QuestionURL != "" {
		lines = append(lines, fmt.Sprintf("*Link:* %s", mp.Data.QuestionURL))
	}
	if mp.AlertCreatorName != "" {
		lines = append(lines, fmt.Sprintf("*Creator:* %s", mp.AlertCreatorName))
	}
	if mp.SentAt != "" {
		lines = append(lines, fmt.Sprintf("*Sent at:* `%s`", mp.SentAt))
	}

	mainText := strings.Join(lines, "\n")

	// Smart formatting of raw_data
	var details string
	rowCount := len(mp.Data.RawData.Rows)

	if rowCount == 0 {
		details = ""
	} else if rowCount <= 3 {
		vertical := buildVerticalAligned(mp.Data.RawData)
		if vertical != "" {
			details = "```" + vertical + "```"
		}
	} else {
		table := buildAlignedTable(mp.Data.RawData)
		if table != "" {
			details = "```" + table + "```"
		}
	}

	var textBuilder strings.Builder
	textBuilder.WriteString("*")
	textBuilder.WriteString(header)
	textBuilder.WriteString("*\n\n")

	if mainText != "" {
		textBuilder.WriteString(mainText)
		textBuilder.WriteString("\n\n")
	}

	if details != "" {
		textBuilder.WriteString(details)
	}

	return map[string]interface{}{
		"text": textBuilder.String(),
	}
}

// sendToSlack sends the payload to Slack Incoming Webhook URL
func sendToSlack(slackPayload map[string]interface{}) error {
	webhookURL := os.Getenv("SLACK_WEBHOOK_URL")
	if webhookURL == "" {
		return fmt.Errorf("SLACK_WEBHOOK_URL is not set")
	}

	body, err := json.Marshal(slackPayload)
	if err != nil {
		return fmt.Errorf("failed to marshal Slack payload: %w", err)
	}

	resp, err := http.Post(webhookURL, "application/json", bytes.NewBuffer(body))
	if err != nil {
		return fmt.Errorf("failed to send to Slack: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("Slack returned status %d: %s", resp.StatusCode, string(respBody))
	}

	return nil
}

// newWebhookHandler returns http.HandlerFunc that logs request body and sends formatted data to Slack
func newWebhookHandler(logFile *os.File) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		defer r.Body.Close()

		// Read full body
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "failed to read body", http.StatusBadRequest)
			return
		}

		_, _ = logFile.WriteString("\n\n--- NEW REQUEST ---\n")
		for name, values := range r.Header {
			for _, v := range values {
				_, _ = logFile.WriteString(fmt.Sprintf("%s: %s\n", name, v))
			}
		}
		_, _ = logFile.Write(body)
		_, _ = logFile.WriteString("\n")

		authHeader := r.Header.Get("Authorization")
		webhookToken := os.Getenv("WEBHOOK_TOKEN")

		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)

			_, _ = logFile.WriteString("\n\n--- NEW RESPONSE ---\n")
			_, _ = logFile.WriteString("unauthorized\n")
			return
		}

		token := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		if subtle.ConstantTimeCompare([]byte(token), []byte(webhookToken)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			_, _ = logFile.WriteString("\n\n--- NEW RESPONSE ---\n")
			_, _ = logFile.WriteString("unauthorized2\n")
			return
		}
		// Log raw JSON to file

		// Parse JSON into struct
		var mp MetabasePayload
		if err := json.Unmarshal(body, &mp); err != nil {
			log.Printf("failed to parse JSON: %v", err)
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}

		// Build Slack message
		slackPayload := buildSlackPayload(mp)

		// Send to Slack
		if err := sendToSlack(slackPayload); err != nil {
			log.Printf("failed to send to Slack: %v", err)
			http.Error(w, "failed to send to Slack", http.StatusInternalServerError)
			return
		}

		// Respond OK to Metabase
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}
}

func main() {
	loadEnv()

	// Open log file for appending
	logFile, err := os.OpenFile("webhooks.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Fatalf("failed to open log file: %v", err)
	}
	defer logFile.Close()

	port := getEnv("PORT", "3000")

	http.HandleFunc("/", newWebhookHandler(logFile))

	addr := ":" + port
	log.Printf("Listening on %s ...", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
