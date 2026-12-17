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
// ADMIN_EMAIL, ADMIN_PASSWORD, SESSION_SECRET (optional), BASE_URL (optional,
// replaces the theme's base_url), THEME_DIR.
func Run(site Site) {
	loadDotEnv(".env")
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch {
	case cmd == "serve":
		err = serve(site, args)
	case site.Commands[cmd] != nil:
		err = site.Commands[cmd](args)
	default:
		names := []string{"serve"}
		for name := range site.Commands {
			names = append(names, name)
		}
		sort.Strings(names[1:])
		err = fmt.Errorf("unknown command %q (want one of: %s)", cmd, strings.Join(names, ", "))
	}
	if err != nil {
		log.Fatal(err)
	}
}

// DBPath is where the database lives: $DB_PATH, or data/blog.db.
func DBPath() string { return envOr("DB_PATH", "data/blog.db") }

func serve(site Site, args []string) error {
	fl := flag.NewFlagSet("serve", flag.ContinueOnError)
	dev := fl.Bool("dev", false, "reload the theme from THEME_DIR (default ./theme) on every request")
	if err := fl.Parse(args); err != nil {
		return err
	}
	themeFS := site.Theme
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
	srv := web.New(web.Options{Store: st, Auth: auth, Theme: load, BaseURL: os.Getenv("BASE_URL"), Handlers: site.Handlers})
	addr := envOr("ADDR", "127.0.0.1:8080")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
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
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
}
