package main

import (
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
)

var tmpl *template.Template

func main() {
	port := os.Getenv("SERVICE_PORT")
	if port == "" {
		port = "3002"
	}

	var err error
	tmpl, err = template.ParseGlob("templates/**/*.html")
	if err != nil {
		log.Fatalf("Failed to parse templates: %v", err)
	}
	log.Println("Templates loaded")

	mux := http.NewServeMux()

	// Static files
	fs := http.FileServer(http.Dir("static"))
	mux.Handle("/static/", http.StripPrefix("/static/", fs))

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"status":"healthy","service":"softphone-web"}`)
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := tmpl.ExecuteTemplate(w, "pages/index.html", map[string]interface{}{
			"PageTitle":    "Softphone",
			"FreeswitchWS": os.Getenv("FREESWITCH_WS_URL"),
		}); err != nil {
			http.Error(w, "Template error", http.StatusInternalServerError)
		}
	})

	log.Printf("Softphone web starting on :%s", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatalf("Failed to start: %v", err)
	}
}

func init() {
	if _, err := os.Stat("templates"); os.IsNotExist(err) {
		ex, _ := os.Executable()
		dir := filepath.Dir(ex)
		os.Chdir(dir)
	}
}
