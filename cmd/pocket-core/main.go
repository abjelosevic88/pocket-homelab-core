// Command pocket-core is the hub of a Pocket Box: the registry Pocket apps
// announce themselves to, the event bus between them, the OpenID Connect
// provider they log in with, and the pairing service that hands a phone
// every service in one QR code. One binary, one SQLite file, one volume.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/abjelosevic88/pocket-homelab-core/internal/config"
	"github.com/abjelosevic88/pocket-homelab-core/internal/crypto"
	"github.com/abjelosevic88/pocket-homelab-core/internal/logring"
	"github.com/abjelosevic88/pocket-homelab-core/internal/server"
	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
	"github.com/abjelosevic88/pocket-homelab-core/web"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "mcp":
			runMCP(os.Args[2:])
			return
		case "version", "--version", "-v":
			fmt.Println("pocket-core", version)
			return
		case "backup":
			runBackup(os.Args[2:])
			return
		case "reset-password":
			runResetPassword(os.Args[2:])
			return
		case "signin":
			runSignin(os.Args[2:])
			return
		case "registration-key":
			runRegistrationKey(os.Args[2:])
			return
		case "enrollment-key":
			runEnrollmentKey(os.Args[2:])
			return
		case "pair":
			runPair(os.Args[2:])
			return
		case "connector":
			runConnector(os.Args[2:])
			return
		case "credentials":
			runCredentials(os.Args[2:])
			return
		case "relay":
			runRelay(os.Args[2:])
			return
		case "installer":
			runInstaller(os.Args[2:])
			return
		case "catalog":
			runCatalog(os.Args[2:])
			return
		case "help", "--help", "-h":
			fmt.Println(`pocket-core — the hub of a Pocket Box: app registry, event bus, OIDC provider, device pairing

Usage:
  pocket-core                        start the server (default)
  pocket-core backup [-o FILE]       write a consistent SQLite backup
  pocket-core credentials claim-box [-email USER] [-only TYPES] [-dry-run]
                                     copy each service's box-wide key into the person's own
                                     credentials (default: first user), so apps reaching
                                     services through Core use it as theirs
  pocket-core reset-password [-email USER] [-password NEW]
                                     set a user's password (default: first user, random password printed)
  pocket-core signin [passwords on|off]
                                     show how people sign in; "passwords on" is the way back in when
                                     password sign-in is off and the identity provider is down (restart after)
  pocket-core registration-key       print the shared key new apps register with ("rotate" replaces it)
  pocket-core enrollment-key <slug>  print a one-time key for one app (re-enrolls it if it is already here)
  pocket-core pair [-email USER]     print a pairing code (and its URL) for a user, from the console
  pocket-core connector [-token T] <type> <action>
                                     drive a connector (test, enable-events, enable-sso, provision <email>, status…)
                                     through the running server's admin API; "pocket-core connector -h" for actions
  pocket-core installer              run the installer agent on the Docker host (Install/Remove
                                     buttons); "pocket-core installer -h" for its settings
  pocket-core catalog build|verify|keygen
                                     build/sign or check the app catalog installers read
  pocket-core version                print version
  pocket-core mcp setup|check         create MCP client credentials or check a running MCP endpoint

Configuration is read from environment variables, see docs/configuration.md.`)
			return
		}
	}
	serve()
}

func newLogger(cfg *config.Config) *slog.Logger {
	var level slog.Level
	switch cfg.LogLevel {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: level}
	out := io.MultiWriter(os.Stdout, logring.Default) // the last lines, for Apps → Pocket Core → Logs
	if cfg.LogFormat == "json" {
		return slog.New(slog.NewJSONHandler(out, opts))
	}
	return slog.New(slog.NewTextHandler(out, opts))
}

func mustLoad() (*config.Config, *slog.Logger, *store.Store) {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	log := newLogger(cfg)
	// A box that already has a database has credentials sealed with its key:
	// a missing key (SECRET_PATH pointing at the wrong place, a mount gone)
	// must stop Core rather than make a new key that opens none of them.
	if _, kerr := os.Stat(cfg.SecretPath); errors.Is(kerr, os.ErrNotExist) {
		if _, derr := os.Stat(cfg.DBPath); derr == nil && os.Getenv("SECRET_KEY_NEW") != "1" {
			log.Error("secret key missing: the database exists, so a new key would open none of its stored credentials; put the key back (check SECRET_PATH) or set SECRET_KEY_NEW=1 to start over",
				"path", cfg.SecretPath, "db", cfg.DBPath)
			os.Exit(1)
		}
	}
	box, err := crypto.LoadBox(cfg.SecretPath)
	if err != nil {
		log.Error("secret key", "path", cfg.SecretPath, "err", err)
		os.Exit(1)
	}
	st, err := store.Open(cfg.DBPath, box, log)
	if err != nil {
		log.Error("open database", "path", cfg.DBPath, "err", err)
		os.Exit(1)
	}
	return cfg, log, st
}

func serve() {
	server.Version = version
	cfg, log, st := mustLoad()
	defer st.Close()

	var webFS fs.FS
	if sub, err := fs.Sub(web.Dist, "dist"); err == nil {
		if f, err := sub.Open("index.html"); err == nil {
			f.Close()
			webFS = sub
		}
	}
	if webFS == nil {
		log.Warn("web UI not embedded; API only (run `make web` before building)")
	}

	srv := server.New(cfg, st, log, webFS)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := srv.Bootstrap(ctx); err != nil {
		log.Error("bootstrap", "err", err)
		os.Exit(1)
	}

	httpSrv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		log.Info("pocket-core started", "version", version, "addr", cfg.Addr(), "base_url", cfg.BaseURL, "issuer", cfg.OIDCIssuer, "db", cfg.DBPath, "auth_mode", cfg.AuthMode)
		for _, w := range cfg.Warnings() {
			log.Warn(w)
		}
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server", "err", err)
			os.Exit(1)
		}
	}()
	<-ctx.Done()
	log.Info("shutting down")
	shutdownCtx, c2 := context.WithTimeout(context.Background(), 15*time.Second)
	defer c2()
	_ = httpSrv.Shutdown(shutdownCtx)
}

func runBackup(args []string) {
	fs := flag.NewFlagSet("backup", flag.ExitOnError)
	out := fs.String("o", "", "output file (default: DATA_DIR/backups/pocket-core-<timestamp>.db)")
	_ = fs.Parse(args)
	cfg, log, st := mustLoad()
	defer st.Close()
	dst := *out
	if dst == "" {
		_ = os.MkdirAll(cfg.DataDir+"/backups", 0o755)
		dst = fmt.Sprintf("%s/backups/pocket-core-%s.db", cfg.DataDir, time.Now().Format("20060102-150405"))
	}
	if err := st.Backup(context.Background(), dst); err != nil {
		log.Error("backup failed", "err", err)
		os.Exit(1)
	}
	fmt.Println(dst)
}

func firstUser(ctx context.Context, st *store.Store, email string) (*store.User, error) {
	if email != "" {
		return st.GetUserByEmail(ctx, email)
	}
	users, err := st.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return nil, errors.New("no users found; finish setup in the browser first")
	}
	return &users[0], nil
}

func runResetPassword(args []string) {
	fs := flag.NewFlagSet("reset-password", flag.ExitOnError)
	email := fs.String("email", "", "user email (default: the first user)")
	password := fs.String("password", "", "new password (default: generate a random one)")
	_ = fs.Parse(args)
	_, log, st := mustLoad()
	defer st.Close()
	ctx := context.Background()
	u, err := firstUser(ctx, st, *email)
	if err != nil {
		log.Error("reset-password: user lookup failed", "err", err)
		os.Exit(1)
	}
	pw := *password
	if pw == "" {
		const alphabet = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			log.Error("reset-password: random", "err", err)
			os.Exit(1)
		}
		for i := range b {
			b[i] = alphabet[int(b[i])%len(alphabet)]
		}
		pw = string(b)
	}
	if len(pw) < 8 {
		log.Error("reset-password: password must be at least 8 characters")
		os.Exit(1)
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		log.Error("reset-password: hash", "err", err)
		os.Exit(1)
	}
	u.PasswordHash = string(h)
	if err := st.UpdateUser(ctx, u); err != nil {
		log.Error("reset-password: save", "err", err)
		os.Exit(1)
	}
	if *password == "" {
		fmt.Printf("Password for %s reset.\nTemporary password: %s\nChange it under Settings → Profile after logging in.\n", u.Email, pw)
	} else {
		fmt.Printf("Password for %s reset.\n", u.Email)
	}
}

// runRegistrationKey prints the shared registration key, or with "rotate" replaces it first.
// The shared key only creates apps that are not enrolled yet (docs/apps.md → Enrollment).
func runRegistrationKey(args []string) {
	_, log, st := mustLoad()
	defer st.Close()
	s, err := st.GetSettings(context.Background())
	if err != nil {
		log.Error("settings", "err", err)
		os.Exit(1)
	}
	if len(args) > 0 && args[0] == "rotate" {
		s.RegistrationKey = crypto.Token("pcreg_", 24)
		if err := st.SaveSettings(context.Background(), s); err != nil {
			log.Error("save settings", "err", err)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "Rotated. Apps already enrolled keep working with their own tokens.")
	}
	if s.RegistrationKey == "" {
		fmt.Println("no registration key yet — start the server once")
		os.Exit(1)
	}
	fmt.Println(s.RegistrationKey)
}

// runEnrollmentKey prints a one-time key for one app slug (CORE_REGISTRATION_KEY of that app).
// For a slug that is already enrolled it lets that app enroll again: its old token stops working.
func runEnrollmentKey(args []string) {
	fs := flag.NewFlagSet("enrollment-key", flag.ExitOnError)
	hours := fs.Int("hours", 24, "how long the key stays valid")
	_ = fs.Parse(args)
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: pocket-core enrollment-key [-hours 24] <app-slug>")
		os.Exit(2)
	}
	slug := strings.ToLower(strings.TrimSpace(fs.Arg(0)))
	_, log, st := mustLoad()
	defer st.Close()
	ctx := context.Background()
	_, err := st.GetAppBySlug(ctx, slug)
	replace := err == nil
	purpose := "manual"
	if replace {
		purpose = "reenroll"
	}
	plain, _, err := st.CreateEnrollmentKey(ctx, slug, purpose, replace, 0, time.Duration(max(*hours, 1))*time.Hour)
	if err != nil {
		log.Error("enrollment key", "err", err)
		os.Exit(1)
	}
	if replace {
		fmt.Fprintf(os.Stderr, "%s is enrolled: this key replaces it (new token and sign-in secret) when used. Valid %dh, once.\n", slug, max(*hours, 1))
	} else {
		fmt.Fprintf(os.Stderr, "One-time key for %s, valid %dh.\n", slug, max(*hours, 1))
	}
	fmt.Println(plain)
}

// runPair prints a pairing code from the console: handy on a box with a
// screen, or over SSH, before the admin has ever logged in to the UI.
func runPair(args []string) {
	fs := flag.NewFlagSet("pair", flag.ExitOnError)
	email := fs.String("email", "", "user to pair the device to (default: the first user)")
	manage := fs.Bool("manage", false, "let the device manage the box (the Pocket Core app; admins only)")
	_ = fs.Parse(args)
	cfg, log, st := mustLoad()
	defer st.Close()
	ctx := context.Background()
	u, err := firstUser(ctx, st, *email)
	if err != nil {
		log.Error("pair", "err", err)
		os.Exit(1)
	}
	if *manage && !u.IsAdmin() {
		log.Error("pair", "err", "-manage needs an admin account")
		os.Exit(1)
	}
	p, err := st.CreatePairing(ctx, u.ID, cfg.PairTTL, *manage)
	if err != nil {
		log.Error("pair", "err", err)
		os.Exit(1)
	}
	fmt.Printf("Pairing code for %s (valid %s):\n\n    %s-%s\n\nOpen Pocket Homelab → Pair with a box, or scan:\n    %s/api/v1/pair/%s/qr.png\n", u.Email, cfg.PairTTL, p.Code[:4], p.Code[4:], cfg.BaseURL, p.Code)
}
