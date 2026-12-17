package blogllermo

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/grillermo/blogllermo/store"
)

func TestLoadDotEnv(t *testing.T) {
	env := strings.Join([]string{
		"# a comment line",
		"",
		"PLAIN=value",
		"DQ=\"double # kept\"",
		"SQ='single # kept'",
		"export EXPORTED=yes",
		"PRESET=from-file",
		"NO_EQUALS_LINE",
		"INLINE=value # a comment",
		"INLINE_TAB=value\t# a comment",
		"HASH=a#b",
		"  SPACED  =  padded  ",
		"DQ_COMMENT=\"a b\" # note",
		"SQ_COMMENT='a # b' # note",
		"EMPTY_COMMENT= # note",
		"EMPTY=",
	}, "\n")
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	keys := []string{"PLAIN", "DQ", "SQ", "EXPORTED", "NO_EQUALS_LINE", "INLINE", "INLINE_TAB", "HASH", "SPACED", "DQ_COMMENT", "SQ_COMMENT", "EMPTY_COMMENT", "EMPTY"}
	for _, k := range keys {
		t.Setenv(k, "") // restored after the test
		os.Unsetenv(k)
	}
	t.Setenv("PRESET", "from-env")

	loadDotEnv(path)

	tests := []struct {
		key, want string
		set       bool
	}{
		{"PLAIN", "value", true},
		{"DQ", "double # kept", true},
		{"SQ", "single # kept", true},
		{"EXPORTED", "yes", true},
		{"PRESET", "from-env", true},
		{"NO_EQUALS_LINE", "", false},
		{"INLINE", "value", true},
		{"INLINE_TAB", "value", true},
		{"HASH", "a#b", true},
		{"SPACED", "padded", true},
		{"DQ_COMMENT", "a b", true},
		{"SQ_COMMENT", "a # b", true},
		{"EMPTY_COMMENT", "", true},
		{"EMPTY", "", true},
	}
	for _, tt := range tests {
		got, set := os.LookupEnv(tt.key)
		if set != tt.set || got != tt.want {
			t.Errorf("%s = %q (set %v), want %q (set %v)", tt.key, got, set, tt.want, tt.set)
		}
	}
}

func TestLoadDotEnvMissingFile(t *testing.T) {
	loadDotEnv(filepath.Join(t.TempDir(), "nope")) // must not panic
}

func TestRunRejectsServeCommand(t *testing.T) {
	site := Site{Commands: map[string]Command{"serve": func([]string) error { return nil }}}
	err := run(site, nil)
	if err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("err = %v, want a reserved-name error", err)
	}
}

func TestRunCommands(t *testing.T) {
	var got []string
	site := Site{Commands: map[string]Command{"migrate": func(args []string) error { got = args; return nil }}}
	if err := run(site, []string{"migrate", "a", "b"}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, " ") != "a b" {
		t.Fatalf("args = %q", got)
	}
	err := run(site, []string{"nope"})
	if err == nil || !strings.Contains(err.Error(), "serve, migrate") {
		t.Fatalf("err = %v, want the list of commands", err)
	}
}

func TestServeNilTheme(t *testing.T) {
	err := serve(Site{}, nil)
	if err == nil || err.Error() != "blogllermo: Site.Theme is nil" {
		t.Fatalf("err = %v", err)
	}
}

func TestServeHelpIsNotAnError(t *testing.T) {
	if err := serve(Site{}, []string{"-h"}); err != nil {
		t.Fatalf("serve -h: %v", err)
	}
}

// serveEnv points serve at a fresh database and a free port, and returns the address.
func serveEnv(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	t.Setenv("ADDR", addr)
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "blog.db"))
	t.Setenv("ADMIN_EMAIL", "me@example.com")
	t.Setenv("ADMIN_PASSWORD", "s3cret")
	t.Setenv("SESSION_SECRET", "")
	t.Setenv("BASE_URL", "")
	return addr
}

func TestServeDevReloadsTheTheme(t *testing.T) {
	addr := serveEnv(t)
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/theme")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("THEME_DIR", dir)

	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- serveCtx(ctx, Site{}, []string{"-dev"}) }()
	defer func() {
		cancel()
		select {
		case err := <-served:
			if err != nil {
				t.Errorf("serve: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Errorf("serve did not stop within 10s of cancel")
		}
	}()

	home := func() string {
		t.Helper()
		for i := 0; ; i++ {
			res, err := http.Get("http://" + addr + "/")
			if err == nil {
				defer res.Body.Close()
				b, _ := io.ReadAll(res.Body)
				return string(b)
			}
			select {
			case err := <-served:
				t.Fatalf("serve ended: %v", err)
			default:
			}
			if i > 200 {
				t.Fatalf("server never answered: %v", err)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	const marker = "reloaded-from-disk"
	if strings.Contains(home(), marker) {
		t.Fatal("marker present before the edit")
	}
	tpl := filepath.Join(dir, "templates", "home.html")
	b, err := os.ReadFile(tpl)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tpl, []byte(strings.Replace(string(b), "<main>", "<main data-x=\""+marker+"\">", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(home(), marker) {
		t.Fatal("-dev did not pick up the edited template")
	}
}

func TestServeRefusesLegacyDatabase(t *testing.T) {
	serveEnv(t)
	db, err := sql.Open("sqlite", "file:"+os.Getenv("DB_PATH"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE posts (id INTEGER PRIMARY KEY, slug TEXT, title TEXT)"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	err = serve(Site{Theme: os.DirFS("testdata/theme")}, nil)
	if !errors.Is(err, store.ErrLegacy) || !strings.Contains(err.Error(), os.Getenv("DB_PATH")) {
		t.Fatalf("err = %v, want ErrLegacy naming the file", err)
	}
}
