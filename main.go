package main

import (
	"io"
	"log"
	"net/http"
	"os"
)

func main() {
	// open log file for append (создастся автоматически, если нет)
	f, err := os.OpenFile("webhooks.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Fatalf("failed to open log file: %v", err)
	}
	defer f.Close()

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// read body
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer r.Body.Close()

		// log format: --- newline body newline
		_, _ = f.WriteString("\n\n--- NEW REQUEST ---\n")
		_, _ = f.Write(body)
		_, _ = f.WriteString("\n")

		// return OK to sender
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"logged"}`))
	})

	log.Println("listening on :4000")
	if err := http.ListenAndServe(":4000", nil); err != nil {
		log.Fatal(err)
	}
}
