// Package blogllermo runs a blog: posts in SQLite, pages drawn by the blog's
// own theme, and in-place editing for the signed-in admin.
//
// A blog's main.go embeds its theme folder and calls Run:
//
//	//go:embed theme
//	var themeFS embed.FS
//
//	func main() {
//		theme, _ := fs.Sub(themeFS, "theme")
//		blogllermo.Run(blogllermo.Site{Theme: theme})
//	}
//
// A directory pattern skips files starting with _ or ., so once the theme has
// partials (templates/_*.html) embed them too, with
// "//go:embed theme theme/templates/_*.html" or "//go:embed all:theme".
package blogllermo

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"

	"github.com/grillermo/blogllermo/store"
	"github.com/grillermo/blogllermo/theme"
	"github.com/grillermo/blogllermo/web"
)

// Command is a blog's own subcommand, such as a one-off migration.
type Command func(args []string) error

type Site struct {
	// Theme holds theme.yml, templates/ and static/.
	Theme fs.FS
	// Commands are extra subcommands: "<binary> <name> args...".
	Commands map[string]Command
	// Handlers are extra routes (http.ServeMux patterns), tried before the theme's pages.
	Handlers map[string]http.Handler
}

// Run loads .env and runs the command named by the first argument:
//
//	serve [-dev]    run the site (the default); -dev reloads the theme from THEME_DIR (default ./theme) on every request
//	<name> args...  one of site.Commands
//
// Environment: ADDR (default 127.0.0.1:8080), DB_PATH (default data/blog.db),
// UPLOADS_DIR (default uploads), ADMIN_EMAIL, ADMIN_PASSWORD, SESSION_SECRET
// (optional), BASE_URL (optional, replaces the theme's base_url), THEME_DIR.
func Run(site Site) {
	loadDotEnv(".env")
	if err := run(site, os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(site Site, args []string) error {
	if _, ok := site.Commands["serve"]; ok {
		return errors.New(`blogllermo: Site.Commands cannot have "serve": the name is reserved`)
	}
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	switch {
	case cmd == "serve":
		return serve(site, args)
	case site.Commands[cmd] != nil:
		return site.Commands[cmd](args)
	default:
		names := []string{"serve"}
		for name := range site.Commands {
			names = append(names, name)
		}
		sort.Strings(names[1:])
		return fmt.Errorf("unknown command %q (want one of: %s)", cmd, strings.Join(names, ", "))
	}
}

// DBPath is where the database lives: $DB_PATH, or data/blog.db.
func DBPath() string { return envOr("DB_PATH", "data/blog.db") }

func serve(site Site, args []string) error { return serveCtx(context.Background(), site, args) }

// serveCtx is serve until ctx ends (or SIGINT/SIGTERM arrives).
func serveCtx(ctx context.Context, site Site, args []string) error {
	fl := flag.NewFlagSet("serve", flag.ContinueOnError)
	dev := fl.Bool("dev", false, "reload the theme from THEME_DIR (default ./theme) on every request")
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil // -h printed the usage; that is not a failure
		}
		return err
	}
	themeFS := site.Theme
	if themeFS == nil && !*dev {
		return errors.New("blogllermo: Site.Theme is nil")
	}
	if *dev {
		themeFS = os.DirFS(envOr("THEME_DIR", "theme"))
	}
	th, err := theme.Load(themeFS)
	if err != nil {
		return err
	}
	load := func() (*theme.Theme, error) { return th, nil }
	if *dev {
		load = func() (*theme.Theme, error) { return theme.Load(themeFS) }
	}
	auth, err := web.NewAuth(os.Getenv("ADMIN_EMAIL"), os.Getenv("ADMIN_PASSWORD"), os.Getenv("SESSION_SECRET"))
	if err != nil {
		return err
	}
	st, err := store.Open(DBPath(), th.Loc)
	if errors.Is(err, store.ErrLegacy) {
		return fmt.Errorf("%s: %w", DBPath(), err)
	}
	if err != nil {
		return err
	}
	defer st.Close()
	srv := web.New(web.Options{Store: st, Auth: auth, Theme: load, BaseURL: os.Getenv("BASE_URL"), Handlers: site.Handlers, UploadsDir: envOr("UPLOADS_DIR", "uploads")})
	addr := envOr("ADDR", "127.0.0.1:8080")
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("listening on http://%s (db %s)", addr, DBPath())
	return srv.ListenAndServe(ctx, addr)
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// loadDotEnv sets KEY=VALUE pairs from path, without overriding variables
// that are already set. A missing file is not an error.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if j := closingQuote(v); j > 0 {
			v = v[1:j] // anything after the closing quote, such as a comment, is dropped
		} else if i := inlineComment(v); i >= 0 {
			v = strings.TrimSpace(v[:i])
		}
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
	if err := sc.Err(); err != nil {
		log.Printf("%s: %v", path, err)
	}
}

// closingQuote returns the index of the quote that closes a value starting
// with ' or ", or -1 when v is not quoted or the quote is never closed.
func closingQuote(v string) int {
	if v == "" || v[0] != '"' && v[0] != '\'' {
		return -1
	}
	if j := strings.IndexByte(v[1:], v[0]); j >= 0 {
		return j + 1
	}
	return -1
}

// inlineComment returns the index of a '#' that starts a comment in an
// unquoted value (at its start, or preceded by a space or tab), or -1.
func inlineComment(v string) int {
	for i := 0; i < len(v); i++ {
		if v[i] == '#' && (i == 0 || v[i-1] == ' ' || v[i-1] == '\t') {
			return i
		}
	}
	return -1
}
