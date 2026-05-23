package main

import (
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

var tmpl *template.Template

func main() {
	port := os.Getenv("SERVICE_PORT")
	if port == "" {
		port = "3000"
	}

	// Template functions
	funcMap := template.FuncMap{
		"formatDate": func(t time.Time) string {
			return t.Format("Jan 02, 2006 15:04")
		},
		"formatDuration": func(seconds int) string {
			m := seconds / 60
			s := seconds % 60
			return fmt.Sprintf("%dm %ds", m, s)
		},
	}

	// Parse templates from filesystem
	var err error
	tmpl, err = template.New("").Funcs(funcMap).ParseGlob("templates/**/*.html")
	if err != nil {
		log.Fatalf("Failed to parse templates: %v", err)
	}
	log.Println("Templates loaded successfully")

	mux := http.NewServeMux()

	// Static files
	fs := http.FileServer(http.Dir("static"))
	mux.Handle("/static/", http.StripPrefix("/static/", fs))

	// Health
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"status":"healthy","service":"dashboard-web"}`)
	})

	// Pages
	mux.HandleFunc("/", servePage("pages/login"))
	mux.HandleFunc("/login", servePage("pages/login"))
	mux.HandleFunc("/dashboard", servePage("pages/dashboard"))
	mux.HandleFunc("/calls", servePage("pages/calls"))
	mux.HandleFunc("/calls/active", servePage("pages/active-calls"))
	mux.HandleFunc("/calls/", servePage("pages/call-detail"))
	mux.HandleFunc("/agents", servePage("pages/agents"))
	mux.HandleFunc("/ai/summaries", servePage("pages/ai-summaries"))
	mux.HandleFunc("/ai/summary/", servePage("pages/ai-summary-detail"))
	mux.HandleFunc("/recordings", servePage("pages/recordings"))
	mux.HandleFunc("/analytics", servePage("pages/analytics"))
	mux.HandleFunc("/analytics/team", servePage("pages/team-analytics"))
	mux.HandleFunc("/analytics/qos", servePage("pages/qos"))
	mux.HandleFunc("/escalations", servePage("pages/escalations"))
	mux.HandleFunc("/notifications", servePage("pages/notifications"))
	mux.HandleFunc("/settings", servePage("pages/settings"))
	mux.HandleFunc("/softphone", servePage("pages/softphone"))

	log.Printf("Dashboard web starting on :%s", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatalf("Failed to start: %v", err)
	}
}

func servePage(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		data := map[string]interface{}{
			"Page":    name,
			"User":    getUserFromCookie(r),
			"APIBase": os.Getenv("API_GATEWAY_URL"),
		}
		if err := tmpl.ExecuteTemplate(w, name+".html", data); err != nil {
			log.Printf("Template error (%s): %v", name, err)
			http.Error(w, "Template error", http.StatusInternalServerError)
		}
	}
}

func getUserFromCookie(r *http.Request) map[string]interface{} {
	cookie, err := r.Cookie("token")
	if err != nil || cookie.Value == "" {
		return nil
	}
	return map[string]interface{}{
		"email":     "admin@acme.com",
		"firstName": "John",
		"lastName":  "Smith",
		"role":      "admin",
		"tenantID":  "00000000-0000-0000-0000-000000000002",
	}
}

func init() {
	// Ensure we can find templates directory
	if _, err := os.Stat("templates"); os.IsNotExist(err) {
		// Try relative to executable (for Docker)
		ex, _ := os.Executable()
		dir := filepath.Dir(ex)
		os.Chdir(dir)
	}
}
