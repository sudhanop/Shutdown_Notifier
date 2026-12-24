package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"shutdownnotifier/internal/api"
	"shutdownnotifier/internal/email"
	"shutdownnotifier/internal/reliability"
	"shutdownnotifier/internal/scheduler"
	"shutdownnotifier/internal/scraper"
	"shutdownnotifier/internal/storage"
)

var (
	version   = "3.0.0"
	buildTime = "unknown"
)

func main() {
	var (
		envFile   = flag.String("env", ".env", "path to .env file")
		port      = flag.Int("port", 1212, "HTTP server port")
		once      = flag.Bool("once", false, "run a single check and exit")
		testEmail = flag.Bool("test-email", false, "send a test email and exit")
		uiDir     = flag.String("ui-dir", "ui/dist", "path to built React UI static files")
	)
	flag.Parse()

	loadEnv(*envFile)

	store := storage.NewManager("./data")
	if err := store.EnsureFiles(); err != nil {
		log.Fatalf("storage init: %v", err)
	}

	cfg, err := store.LoadConfig()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if d := os.Getenv("DATA_DIR"); d != "" {
		cfg.DataDir = d
	}

	// Seed recipients from NOTIFY_RECIPIENTS env on first run (convenience).
	if recs, _ := store.LoadRecipients(); len(recs) == 0 {
		if raw := os.Getenv("NOTIFY_RECIPIENTS"); raw != "" {
			for _, e := range strings.Split(raw, ",") {
				e = strings.TrimSpace(e)
				if e != "" {
					store.AddRecipient(e, "")
				}
			}
			log.Printf("seeded %d recipient(s) from NOTIFY_RECIPIENTS", len(strings.Split(raw, ",")))
		}
	}

	smtpPass := os.Getenv(cfg.SMTP.PasswordEnv)
	if smtpPass == "" {
		log.Fatalf("SMTP password not set. Set env %s in .env", cfg.SMTP.PasswordEnv)
	}

	sender := email.New(cfg, smtpPass, store)

	scraper := scraper.New()

	sched, err := scheduler.New(cfg.Timezone, cfg.CheckTime)
	if err != nil {
		log.Fatalf("scheduler: %v", err)
	}

	app := api.New(store, sender, scraper, sched, cfg)

	// ---- Startup validation (fail fast if environment is broken) ----
	if err := validateStartup(cfg, smtpPass, store); err != nil {
		log.Fatalf("startup validation failed: %v", err)
	}

	// Process any pending queue on startup (reliability: never lose emails).
	if sent, failed, err := app.ProcessQueue(); err != nil {
		log.Printf("startup queue process: %v", err)
	} else {
		log.Printf("startup queue processed: sent=%d failed=%d", sent, failed)
	}

	if *once {
		ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
		defer cancel()
		out, err := app.RunCheck(ctx)
		if err != nil {
			log.Fatalf("check failed: %v", err)
		}
		log.Printf("check complete: status=%s locations=%d emails_sent=%d emails_failed=%d", out.Status, len(out.Results), out.EmailsSent, out.EmailsFailed)
		return
	}

	if *testEmail {
		sent, failed, err := sender.SendTest()
		if err != nil {
			log.Fatalf("test email failed: %v", err)
		}
		log.Printf("test email sent: sent=%d failed=%d", sent, failed)
		return
	}

	if cfg.RunOnStart {
		go func() {
			log.Println("running startup check...")
			ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
			defer cancel()
			if out, err := app.RunCheck(ctx); err != nil {
				log.Printf("startup check failed: %v", err)
			} else {
				log.Printf("startup check: status=%s locations=%d emails_sent=%d", out.Status, len(out.Results), out.EmailsSent)
			}
		}()
	}

	go schedulerLoop(app)

	mux := http.NewServeMux()
	mux.Handle("/api/", app.Routes())
	mux.HandleFunc("/", serveUI(*uiDir))

	srv := &http.Server{
		Addr:              ":" + strconv.Itoa(*port),
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("EB Shutdown Notifier v%s (build %s) listening on :%d", version, buildTime, *port)
		log.Printf("Watching %d location(s): %s | Check time: %s %s", len(cfg.ActiveLocations()), cfg.Area, cfg.CheckTime, cfg.Timezone)
		log.Printf("UI: http://localhost:%d/  |  API: http://localhost:%d/api/", *port, *port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	log.Println("stopped")
}

func schedulerLoop(app *api.App) {
	queueTicker := time.NewTicker(1 * time.Minute)
	defer queueTicker.Stop()

	for {
		now := time.Now()
		next := app.SchedulerNextRun(now)
		timer := time.NewTimer(time.Until(next))

		select {
		case <-queueTicker.C:
			if sent, failed, err := app.ProcessQueue(); err != nil {
				log.Printf("queue process: %v", err)
			} else if sent+failed > 0 {
				log.Printf("queue processed: sent=%d failed=%d", sent, failed)
			}
		case <-timer.C:
			ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
			if out, err := app.RunCheck(ctx); err != nil {
				log.Printf("scheduled check failed: %v", err)
			} else {
				log.Printf("scheduled check: status=%s locations=%d emails_sent=%d emails_failed=%d", out.Status, len(out.Results), out.EmailsSent, out.EmailsFailed)
			}
			cancel()
		}
	}
}

func serveUI(dir string) http.HandlerFunc {
	fs := http.FileServer(http.Dir(dir))
	return func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path != "/" {
			if _, err := os.Stat(filepath.Join(dir, path)); err == nil {
				fs.ServeHTTP(w, r)
				return
			}
			if !strings.Contains(path, ".") {
				if _, err := os.Stat(filepath.Join(dir, path+".js")); err == nil {
					http.ServeFile(w, r, filepath.Join(dir, path+".js"))
					return
				}
			}
		}
		http.ServeFile(w, r, filepath.Join(dir, "index.html"))
	}
}

func loadEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		// Strip a matching pair of surrounding quotes from the value.
		if len(val) >= 2 {
			if (val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
		}
		if key != "" {
			os.Setenv(key, val)
		}
	}
}

// validateStartup runs fail-fast checks before the HTTP server starts listening.
// If SMTP credentials are invalid or required config is missing, the process
// exits immediately so the operator is alerted rather than running blind.
func validateStartup(cfg storage.Config, smtpPass string, store *storage.Manager) error {
	if len(cfg.ActiveLocations()) == 0 {
		return fmt.Errorf("no active locations configured; add one in Configuration or config.json")
	}
	if cfg.EBPortalURL == "" {
		return fmt.Errorf("eb_portal_url is empty in config.json")
	}
	if cfg.OutageFeedURL == "" {
		return fmt.Errorf("outage_feed_url is empty in config.json")
	}
	if cfg.SMTP.Host == "" {
		return fmt.Errorf("smtp.host is empty in config.json")
	}
	if cfg.SMTP.Username == "" {
		return fmt.Errorf("smtp.username is empty in config.json")
	}
	if smtpPass == "" {
		return fmt.Errorf("smtp password is empty; set env %s in .env", cfg.SMTP.PasswordEnv)
	}

	// Check recipients from the store (seeded from NOTIFY_RECIPIENTS or added via UI).
	recs, err := store.LoadRecipients()
	if err != nil {
		return fmt.Errorf("load recipients: %w", err)
	}
	activeRecs := storage.ActiveEmails(recs)
	if len(activeRecs) == 0 {
		return fmt.Errorf("no active recipients configured; set NOTIFY_RECIPIENTS in .env or add via UI")
	}

	// Probe SMTP AUTH (no email sent). Warn if it fails — emails will still be
	// retried at send time, so we don't block startup on a transient SMTP issue.
	smtpOk := true
	if err := reliability.SMTPProbe(cfg.SMTP.Host, cfg.SMTP.Port, cfg.SMTP.Username, smtpPass, 5*time.Second); err != nil {
		smtpOk = false
		log.Printf("startup validation WARNING: SMTP probe failed (%v). Server still starting; emails will retry at send time.", err)
	} else {
		log.Printf("startup validation OK: SMTP auth succeeded, %d active recipient(s) configured", len(activeRecs))
	}
	if !smtpOk {
		log.Printf("startup validation WARNING: SMTP auth could not be verified (%s:%d). Check SMTP_PASS in .env.", cfg.SMTP.Host, cfg.SMTP.Port)
	}
	return nil
}
