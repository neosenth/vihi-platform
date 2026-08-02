package main

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// Migration describes one service's schema bootstrap.
//
// It replaces the three k8s initContainers (db-init -> migrate ->
// grant-permissions) with a single Cloud Run Job step, adapted for Neon:
//
//   - the databases + the single owner role are provisioned on Neon
//     (Phase 2.1); we only CREATE DATABASE when MIGRATE_CREATE_DATABASES=true
//     and the DB is missing.
//   - CREATE EXTENSION is allowed for the Neon owner role, so extensions are
//     installed with the app credentials instead of a superuser.
//   - grant-permissions is a no-op: one owner role owns every object.
type Migration struct {
	Name       string
	DBName     string
	Extensions []string

	// exactly one of:
	Path    string   // golang-migrate directory
	Command []string // custom runner (python services)
	SQLFile string   // idempotent .sql applied with psql (vihi-web)

	Dir string            // working directory for Command
	Env map[string]string // extra env for Command
}

var migrations = []Migration{
	{Name: "user-service", DBName: "vihi_user_db", Extensions: []string{"uuid-ossp", "pgcrypto", "pg_trgm"}, Path: "/app/user-service/migrations"},
	{Name: "video-service", DBName: "vihi_video_db", Extensions: []string{"postgis", "pg_trgm", "pgcrypto"}, Path: "/app/video-service/migrations"},
	// timescaledb intentionally dropped — Neon has no timescale and the
	// hypertables carried no Timescale-only features (plan Phase 1.7).
	{Name: "interaction-service", DBName: "vihi_interaction_db", Extensions: []string{"pgcrypto"}, Path: "/app/interaction-service/migrations"},
	{Name: "chat-service", DBName: "vihi_chat_db", Extensions: []string{"uuid-ossp", "pgcrypto"}, Path: "/app/chat-service/migrations"},
	{Name: "content-service", DBName: "vihi_content_db", Path: "/app/content-service/migrations"},
	{Name: "feed-service", DBName: "vihi_feed_db", Extensions: []string{"uuid-ossp", "postgis", "vector"}, Path: "/app/feed-service/migrations"},
	{Name: "notification-service", DBName: "vihi_notification_db", Extensions: []string{"uuid-ossp", "pgcrypto"}, Path: "/app/notification-service/migrations"},
	{Name: "link-service", DBName: "vihi_share_link_db", Extensions: []string{"uuid-ossp", "pgcrypto"}, Path: "/app/link-service/migrations"},
	{Name: "booking-service", DBName: "vihi_booking_db", Extensions: []string{"uuid-ossp", "postgis", "pgcrypto"}, Path: "/app/booking-service/migrations"},
	{Name: "localization-service", DBName: "vihi_localization_db", Extensions: []string{"pgcrypto"}, Path: "/app/localization-service/migrations"},
	{Name: "verification-service", DBName: "vihi_verification_db", Extensions: []string{"pgcrypto"}, Path: "/app/verification-service/migrations"},
	{Name: "admin-service", DBName: "vihi_admin_db", Extensions: []string{"pgcrypto"}, Path: "/app/admin-service/migrations"},
	{
		Name: "ai-service", DBName: "vihi_ai_db",
		Command: []string{"/opt/venv/ai/bin/python", "-m", "scripts.migrate", "up"},
		Dir:     "/opt/ai-service",
		// Blank DATABASE_URL forces scripts/migrate.py down the DB_* path,
		// which passes ssl=True to asyncpg instead of relying on a sslmode
		// query parameter.
		Env: map[string]string{"DATABASE_URL": ""},
	},
	{
		Name: "feed-ml", DBName: "vihi_feed_ml_db", Extensions: []string{"vector"},
		// `python -m alembic`, not the bin/alembic console script. The
		// assembled image builds its venvs with `venv --without-pip` and drops
		// prebuilt site-packages in, which gives you an interpreter but no
		// entry-point scripts. Module invocation works in both that image and
		// the compiling one, so this is the portable form.
		Command: []string{"/opt/venv/feed-ml/bin/python", "-m", "alembic", "upgrade", "head"},
		Dir:     "/opt/feed-ml",
	},
	{Name: "vihi-web", DBName: "vihi_web_db", Extensions: []string{"pgcrypto"}, SQLFile: "/opt/vihi-web/init.sql"},
	// search-service ships a migrations/ dir but has no DB wiring at all
	// (no DB_* env, no db-init in k8s) — deliberately not run. See README.
}

func dsn(dbName string) string {
	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD")),
		Host:   envOr("DB_HOST", "127.0.0.1") + ":" + envOr("DB_PORT", "5432"),
		Path:   "/" + dbName,
	}
	q := url.Values{}
	q.Set("sslmode", envOr("DB_SSLMODE", "require"))
	u.RawQuery = q.Encode()
	return u.String()
}

func redact(s string) string {
	return regexp.MustCompile(`//([^:/@]+):[^@]*@`).ReplaceAllString(s, "//$1:***@")
}

func psql(dbName string, args ...string) (string, error) {
	full := append([]string{"-v", "ON_ERROR_STOP=1", "-X", "-q", dsn(dbName)}, args...)
	cmd := exec.Command("psql", full...)
	cmd.Env = append(os.Environ(), "PGCONNECT_TIMEOUT=15")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func runMigrate() int {
	logf("migrate", "MODE=migrate host=%s user=%s sslmode=%s",
		os.Getenv("DB_HOST"), os.Getenv("DB_USER"), envOr("DB_SSLMODE", "require"))

	if os.Getenv("DB_HOST") == "" || os.Getenv("DB_USER") == "" {
		logf("migrate", "FATAL DB_HOST/DB_USER not set")
		return 1
	}

	only := map[string]bool{}
	for _, n := range strings.Split(os.Getenv("MIGRATE_ONLY"), ",") {
		if n = strings.TrimSpace(n); n != "" {
			only[n] = true
		}
	}

	if envOr("MIGRATE_CREATE_DATABASES", "false") == "true" {
		if !ensureDatabases(only) {
			return 1
		}
	}

	failed := []string{}
	for _, m := range migrations {
		if len(only) > 0 && !only[m.Name] {
			continue
		}
		started := time.Now()
		logf("migrate", "=== %s (%s)", m.Name, m.DBName)
		if err := runOne(m); err != nil {
			logf("migrate", "FAILED %s after %s: %v", m.Name, time.Since(started).Round(time.Millisecond), err)
			failed = append(failed, m.Name)
			if envOr("MIGRATE_FAIL_FAST", "true") == "true" {
				break
			}
			continue
		}
		logf("migrate", "OK %s in %s", m.Name, time.Since(started).Round(time.Millisecond))
	}
	if len(failed) > 0 {
		logf("migrate", "FAILED: %s", strings.Join(failed, ", "))
		return 1
	}
	logf("migrate", "all migrations complete")
	return 0
}

// ensureDatabases creates any missing database, connecting through the
// maintenance database (MIGRATE_BOOTSTRAP_DB, default "postgres"). On Neon the
// databases are normally provisioned out-of-band, so this is opt-in.
func ensureDatabases(only map[string]bool) bool {
	boot := envOr("MIGRATE_BOOTSTRAP_DB", "postgres")
	for _, m := range migrations {
		if len(only) > 0 && !only[m.Name] {
			continue
		}
		out, err := psql(boot, "-tAc", fmt.Sprintf("SELECT 1 FROM pg_database WHERE datname='%s'", m.DBName))
		if err != nil {
			logf("migrate", "FATAL cannot query %s on %s: %s", m.DBName, boot, strings.TrimSpace(out))
			return false
		}
		if strings.TrimSpace(out) == "1" {
			continue
		}
		logf("migrate", "creating database %s", m.DBName)
		if out, err := psql(boot, "-c", fmt.Sprintf("CREATE DATABASE %q", m.DBName)); err != nil {
			logf("migrate", "FATAL CREATE DATABASE %s: %s", m.DBName, strings.TrimSpace(out))
			return false
		}
	}
	return true
}

func runOne(m Migration) error {
	for _, ext := range m.Extensions {
		out, err := psql(m.DBName, "-c", fmt.Sprintf("CREATE EXTENSION IF NOT EXISTS %q", ext))
		if err != nil {
			return fmt.Errorf("create extension %s: %s", ext, strings.TrimSpace(out))
		}
		logf("migrate", "  extension %s ready", ext)
	}

	switch {
	case m.Path != "":
		return runGolangMigrate(m)
	case m.SQLFile != "":
		out, err := psql(m.DBName, "-f", m.SQLFile)
		if s := strings.TrimSpace(out); s != "" {
			logf("migrate", "  %s", s)
		}
		return err
	case len(m.Command) != 0:
		return runCommandMigration(m)
	}
	return fmt.Errorf("migration %s has no runner", m.Name)
}

func runGolangMigrate(m Migration) error {
	if _, err := os.Stat(m.Path); err != nil {
		return fmt.Errorf("migrations dir missing: %w", err)
	}
	url := dsn(m.DBName)
	run := func(args ...string) (string, error) {
		cmd := exec.Command("/usr/local/bin/migrate", args...)
		cmd.Env = os.Environ()
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run("-path", m.Path, "-database", url, "up")
	emit(out)
	if err == nil {
		return nil
	}
	if strings.Contains(out, "no change") {
		return nil
	}
	// Dirty-state repair, mirroring the old shared migrate.sh.
	vout, _ := run("-path", m.Path, "-database", url, "version")
	emit(vout)
	ver := regexp.MustCompile(`(?m)^\s*(\d+)`).FindStringSubmatch(vout)
	if ver == nil {
		return fmt.Errorf("migrate up failed (%s) and version unreadable", redact(err.Error()))
	}
	logf("migrate", "  forcing version %s to clear dirty state", ver[1])
	if fout, ferr := run("-path", m.Path, "-database", url, "force", ver[1]); ferr != nil {
		emit(fout)
		return fmt.Errorf("force %s: %v", ver[1], ferr)
	}
	out2, err2 := run("-path", m.Path, "-database", url, "up")
	emit(out2)
	if err2 != nil && !strings.Contains(out2, "no change") {
		return fmt.Errorf("migrate up after dirty repair: %v", err2)
	}
	return nil
}

func runCommandMigration(m Migration) error {
	cmd := exec.Command(m.Command[0], m.Command[1:]...)
	cmd.Dir = m.Dir
	env := map[string]string{
		"DB_NAME":          m.DBName,
		"DB_HOST":          "${DB_HOST}",
		"DB_PORT":          "${DB_PORT:-5432}",
		"DB_SSLMODE":       "${DB_SSLMODE:-require}",
		"DATABASE_URL":     databaseURL(m.DBName),
		"PYTHONUNBUFFERED": "1",
	}
	for k, v := range m.Env {
		env[k] = v
	}
	cmd.Env = buildEnv(Proc{Name: m.Name + "-migrate", Env: env})
	out, err := cmd.CombinedOutput()
	emit(string(out))
	return err
}

func emit(s string) {
	for _, line := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		logf("migrate", "  %s", redact(line))
	}
}
