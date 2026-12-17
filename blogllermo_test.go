package blogllermo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
