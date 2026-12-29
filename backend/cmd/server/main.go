// Command server runs the Kansas website API.
//
//	kansas-api                                    run the HTTP server
//	kansas-api create-admin -email E -name N      create an admin (password read from stdin)
//	kansas-api reset-password -email E            set a new password (read from stdin)
//	kansas-api seed-staff -domain D               add one account per role: <role>@D, password <Role>@6174,
//	                                              which must be changed at first sign-in
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rraj78502/Kansas/backend/internal/ai"
	"github.com/rraj78502/Kansas/backend/internal/api"
	"github.com/rraj78502/Kansas/backend/internal/notify"
	"github.com/rraj78502/Kansas/backend/internal/store"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	var err error
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "create-admin":
			err = createAdmin(os.Args[2:])
		case "reset-password":
			err = resetPassword(os.Args[2:])
		case "seed-staff":
			err = seedStaff(os.Args[2:])
		default:
			err = fmt.Errorf("unknown command %q (want create-admin, reset-password or seed-staff)", os.Args[1])
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := openDB(ctx, log)
	if err != nil {
		return err
	}
	defer pool.Close()
	log.Info("database ready")

	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir != "" {
		if err := os.MkdirAll(uploadDir, 0o755); err != nil {
			return fmt.Errorf("UPLOAD_DIR: %w", err)
		}
	}
	docsDir := os.Getenv("DOCS_DIR")
	if docsDir != "" {
		if err := os.MkdirAll(docsDir, 0o700); err != nil {
			return fmt.Errorf("DOCS_DIR: %w", err)
		}
	}
	log.Info("application documents", "configured", docsDir != "")
	filesDir := os.Getenv("FILES_DIR")
	if filesDir != "" {
		if err := os.MkdirAll(filesDir, 0o700); err != nil {
			return fmt.Errorf("FILES_DIR: %w", err)
		}
	}
	mailer := &notify.SMTP{
		Host:     os.Getenv("SMTP_HOST"),
		Port:     os.Getenv("SMTP_PORT"),
		Username: os.Getenv("SMTP_USERNAME"),
		Password: os.Getenv("SMTP_PASSWORD"),
		From:     os.Getenv("SMTP_FROM"),
	}
	log.Info("email notifications", "configured", mailer.Configured())

	var pusher notify.Pusher
	if path := os.Getenv("FCM_SERVICE_ACCOUNT_FILE"); path != "" {
		fcm, err := notify.LoadFCM(path)
		if err != nil {
			// Keep the site running; only push sending is unavailable.
			log.Error("push notifications disabled", "err", err)
		} else {
			pusher = fcm
		}
	}
	log.Info("push notifications", "configured", pusher != nil)

	model := envOr("CLAUDE_MODEL", ai.DefaultModel)
	aiClient := ai.New(os.Getenv("ANTHROPIC_API_KEY"), model)
	log.Info("ai features", "configured", aiClient.Configured(), "model", model)

	srv := api.New(store.NewPostgres(pool), api.Config{
		TrustProxy:       os.Getenv("TRUST_PROXY") == "true",
		FilesDir:         filesDir,
		DocsDir:          docsDir,
		CookieSecure:     os.Getenv("COOKIE_SECURE") != "false",
		UploadDir:        uploadDir,
		RevalidateURL:    os.Getenv("REVALIDATE_URL"),
		RevalidateSecret: os.Getenv("REVALIDATE_SECRET"),
		PublicURL:        os.Getenv("PUBLIC_URL"),
		Mailer:           mailer,
		Pusher:           pusher,
		SMS:              &notify.Sparrow{Token: os.Getenv("SMS_TOKEN"), From: os.Getenv("SMS_FROM"), URL: os.Getenv("SMS_URL")},
		InternalSecret:   os.Getenv("INTERNAL_API_SECRET"),
		AI:               aiClient,
		AIModel:          model,
		GeoIPURL:         geoIPURL(),
	}, log)

	srv.RefreshWebsiteOnStart(ctx)
	go srv.RunAnalyticsJobs(ctx)
	go srv.RunFileJobs(ctx)
	go srv.RunCampaignJobs(ctx)
	go srv.RunAutomationJobs(ctx)

	addr := envOr("LISTEN_ADDR", ":"+envOr("PORT", "8080"))
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      60 * time.Second, // CSV exports
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", addr)
		errCh <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return httpServer.Shutdown(shutdownCtx)
}

// openDB connects (retrying while the database starts) and applies migrations.
func openDB(ctx context.Context, log *slog.Logger) (*pgxpool.Pool, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return nil, errors.New("DATABASE_URL is required, e.g. postgres://kansas:kansas@localhost:5432/kansas?sslmode=disable")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	for attempt := 1; ; attempt++ {
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err = pool.Ping(pingCtx)
		cancel()
		if err == nil {
			break
		}
		if attempt == 15 {
			pool.Close()
			return nil, err
		}
		log.Warn("waiting for database", "attempt", attempt, "err", err)
		select {
		case <-ctx.Done():
			pool.Close()
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	if err := store.Migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func readPassword() (string, error) {
	if fi, _ := os.Stdin.Stat(); fi.Mode()&os.ModeCharDevice != 0 {
		fmt.Fprint(os.Stderr, "Password (input is shown): ")
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return "", errors.New("no password given on stdin")
	}
	pw := strings.TrimRight(line, "\r\n")
	if msg := api.ValidatePassword(pw); msg != "" {
		return "", errors.New(msg)
	}
	return pw, nil
}

func cliStore() (*store.Postgres, func(), error) {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	pool, err := openDB(context.Background(), log)
	if err != nil {
		return nil, nil, err
	}
	return store.NewPostgres(pool), pool.Close, nil
}

func createAdmin(args []string) error {
	fs := flag.NewFlagSet("create-admin", flag.ExitOnError)
	email := fs.String("email", "", "login email")
	name := fs.String("name", "Administrator", "display name")
	fs.Parse(args) //nolint:errcheck
	if *email == "" {
		return errors.New("-email is required")
	}
	pw, err := readPassword()
	if err != nil {
		return err
	}
	hash, err := api.HashPassword(pw)
	if err != nil {
		return err
	}
	st, closeFn, err := cliStore()
	if err != nil {
		return err
	}
	defer closeFn()
	admin, err := st.GetRoleByName(context.Background(), "Admin")
	if err != nil {
		return fmt.Errorf("find Admin role: %w", err)
	}
	u, err := st.CreateUser(context.Background(), strings.ToLower(strings.TrimSpace(*email)), strings.TrimSpace(*name), hash, admin.ID, false)
	if errors.Is(err, store.ErrConflict) {
		return errors.New("an admin with that email already exists; use reset-password")
	}
	if err != nil {
		return err
	}
	fmt.Printf("created admin #%d %s\n", u.ID, u.Email)
	return nil
}

func resetPassword(args []string) error {
	fs := flag.NewFlagSet("reset-password", flag.ExitOnError)
	email := fs.String("email", "", "login email")
	fs.Parse(args) //nolint:errcheck
	if *email == "" {
		return errors.New("-email is required")
	}
	pw, err := readPassword()
	if err != nil {
		return err
	}
	hash, err := api.HashPassword(pw)
	if err != nil {
		return err
	}
	st, closeFn, err := cliStore()
	if err != nil {
		return err
	}
	defer closeFn()
	ctx := context.Background()
	u, err := st.GetUserByEmail(ctx, strings.ToLower(strings.TrimSpace(*email)))
	if err != nil {
		return fmt.Errorf("find admin: %w", err)
	}
	if err := st.SetPassword(ctx, u.ID, hash, false); err != nil {
		return err
	}
	// Log the account out everywhere.
	if err := st.DeleteOtherSessions(ctx, u.ID, []byte{}); err != nil {
		return err
	}
	fmt.Printf("password reset for %s\n", u.Email)
	return nil
}

// seedStaff adds one sign-in for each role, named after the role, so each kind
// of access can be tried out. Existing accounts are left alone. The starting
// password follows a pattern anyone could guess, so it only works once: the
// account must choose its own password at first sign-in.
func seedStaff(args []string) error {
	fs := flag.NewFlagSet("seed-staff", flag.ExitOnError)
	domain := fs.String("domain", "", "email domain, e.g. kansas.edu.np")
	fs.Parse(args) //nolint:errcheck
	d := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(*domain, "@")))
	if d == "" || strings.ContainsAny(d, " @/") {
		return errors.New("-domain is required, e.g. -domain kansas.edu.np")
	}
	st, closeFn, err := cliStore()
	if err != nil {
		return err
	}
	defer closeFn()
	ctx := context.Background()
	roles, err := st.ListRoles(ctx)
	if err != nil {
		return err
	}
	for _, role := range roles {
		local := strings.ToLower(strings.Join(strings.Fields(role.Name), "."))
		email := local + "@" + d
		password := strings.Join(strings.Fields(role.Name), "") + "@6174"
		hash, err := api.HashPassword(password)
		if err != nil {
			return err
		}
		u, err := st.CreateUser(ctx, email, role.Name, hash, role.ID, true)
		if errors.Is(err, store.ErrConflict) {
			fmt.Printf("exists   %-28s %s\n", email, role.Name)
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: %w", email, err)
		}
		fmt.Printf("created  %-28s %-13s #%d (password %s, to be changed at first sign-in)\n", email, role.Name, u.ID, password)
	}
	return nil
}

// geoIPURL picks the visitor location service: ip-api.com's paid HTTPS
// endpoint when IPAPI_KEY is set, its free endpoint otherwise, or none when
// GEOIP_URL=off.
func geoIPURL() string {
	switch v := os.Getenv("GEOIP_URL"); v {
	case "off":
		return ""
	case "":
	default:
		return v
	}
	if key := os.Getenv("IPAPI_KEY"); key != "" {
		return "https://pro.ip-api.com/batch?key=" + key
	}
	return "http://ip-api.com/batch"
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
