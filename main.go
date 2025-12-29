package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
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

// buildTableMarkdown builds a simple markdown-style table for Slack
func buildTableMarkdown(raw MetabaseRawData) string {
	if len(raw.Cols) == 0 {
		return ""
	}

	var b strings.Builder

	// Header row
	b.WriteString(strings.Join(raw.Cols, " | "))
	b.WriteString("\n")

	// Separator row (Slack does not require real markdown tables, but this looks nice in code block)
	sep := make([]string, len(raw.Cols))
	for i := range sep {
		sep[i] = "---"
	}
	b.WriteString(strings.Join(sep, " | "))
	b.WriteString("\n")

	// Data rows
	for _, row := range raw.Rows {
		values := make([]string, len(raw.Cols))
		for i := range raw.Cols {
			if i < len(row) && row[i] != nil {
				values[i] = fmt.Sprintf("%v", row[i])
			} else {
				values[i] = ""
			}
		}
		b.WriteString(strings.Join(values, " | "))
		b.WriteString("\n")
	}

	return b.String()
}

// buildSlackPayload builds a Slack Incoming Webhook payload from Metabase payload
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

	// Build table
	table := buildTableMarkdown(mp.Data.RawData)

	var textBuilder strings.Builder
	textBuilder.WriteString("*")
	textBuilder.WriteString(header)
	textBuilder.WriteString("*\n\n")
	if mainText != "" {
		textBuilder.WriteString(mainText)
		textBuilder.WriteString("\n\n")
	}
	if table != "" {
		// Put the table in a code block so Slack preserves formatting
		textBuilder.WriteString("```")
		textBuilder.WriteString(table)
		textBuilder.WriteString("```")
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

// newWebhookHandler returns http.HandlerFunc that logs request body and sends raw_data to Slack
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

		// Log raw JSON to file
		_, _ = logFile.WriteString("\n\n--- NEW REQUEST ---\n")
		_, _ = logFile.Write(body)
		_, _ = logFile.WriteString("\n")

		// Parse JSON into struct
		var mp MetabasePayload
		if err := json.Unmarshal(body, &mp); err != nil {
			log.Printf("failed to parse JSON: %v", err)
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}

		// Build Slack message only from raw_data (plus немного мета-инфы сверху)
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
