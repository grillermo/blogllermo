package web

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"path"
	"regexp"
	"strings"
	"testing"
)

func TestImageFieldValues(t *testing.T) {
	ts, st := testServer(t)
	c := signIn(t, ts)
	for value, want := range map[string]int{
		"/uploads/2026/12/a-1b2c3d.png": http.StatusOK,
		"https://example.org/a.png":     http.StatusOK,
		"":                              http.StatusOK,
		"javascript:alert(1)":           http.StatusUnprocessableEntity,
		"/etc/passwd":                   http.StatusUnprocessableEntity,
		"/uploads/../t.db":              http.StatusUnprocessableEntity,
		"/uploads/%2e%2e/t.db":          http.StatusUnprocessableEntity,
		"/uploads/":                     http.StatusUnprocessableEntity,
		"ftp://example.org/a.png":       http.StatusUnprocessableEntity,
	} {
		if code, _ := send(t, c, "PUT", ts.URL+"/api/posts/1/fields/cover", `{"value":"`+value+`"}`); code != want {
			t.Errorf("%q: %d, want %d", value, code, want)
		}
	}
	// A refused value leaves the field as it was.
	send(t, c, "PUT", ts.URL+"/api/posts/1/fields/cover", `{"value":"https://example.org/b.png"}`)
	send(t, c, "PUT", ts.URL+"/api/posts/1/fields/cover", `{"value":"javascript:alert(1)"}`)
	if p, _ := st.PostBySlug("hello"); p.Field("cover") != "https://example.org/b.png" {
		t.Fatalf("cover %q", p.Field("cover"))
	}
}

// pngBytes is a 1×1 PNG.
var pngBytes, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")

func uploadFile(t *testing.T, c *http.Client, u, filename string, data []byte) (int, map[string]any) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", filename)
	fw.Write(data)
	mw.Close()
	req, _ := http.NewRequest("POST", u, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestUploads(t *testing.T) {
	ts, _ := testServer(t)
	api := ts.URL + "/api/uploads"
	anon := client(ts)
	if code, _ := uploadFile(t, anon, api, "a.png", pngBytes); code != http.StatusUnauthorized {
		t.Fatalf("anonymous upload: %d", code)
	}
	c := signIn(t, ts)
	code, out := uploadFile(t, c, api, "Mi Foto Ñandú.PNG", pngBytes)
	u, _ := out["url"].(string)
	if code != 200 || !regexp.MustCompile(`^/uploads/\d{4}/\d{2}/mi-foto-nandu-[0-9a-f]{6}\.png$`).MatchString(u) {
		t.Fatalf("upload: %d %v", code, out)
	}
	res, body := get(t, anon, ts.URL+u)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" || res.Header.Get("Cache-Control") != "public, max-age=31536000, immutable" || body != string(pngBytes) {
		t.Fatalf("GET %s: %d %v", u, res.StatusCode, res.Header)
	}
	// The extension is the content's: a PNG named .jpg is saved as .png; a nameless one is "image".
	if _, out := uploadFile(t, c, api, "photo.jpg", pngBytes); !strings.HasSuffix(out["url"].(string), ".png") {
		t.Fatalf("renamed: %v", out)
	}
	if _, out := uploadFile(t, c, api, "¿?.png", pngBytes); !strings.Contains(out["url"].(string), "/image-") {
		t.Fatalf("nameless: %v", out)
	}
	for name, data := range map[string][]byte{
		"a.html": []byte("<script>alert(1)</script>"),
		"a.svg":  []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"a.png":  []byte("not really a png"),
	} {
		if code, _ := uploadFile(t, c, api, name, data); code != http.StatusUnsupportedMediaType {
			t.Errorf("%s: %d", name, code)
		}
	}
	big := append(append([]byte{}, pngBytes...), make([]byte, 1<<20)...) // over the test theme's 1 MB
	if code, _ := uploadFile(t, c, api, "big.png", big); code != http.StatusRequestEntityTooLarge {
		t.Errorf("big: %d", code)
	}
	if code, _ := send(t, c, "POST", api, "{}"); code != http.StatusBadRequest {
		t.Errorf("not multipart: %d", code)
	}
	var form bytes.Buffer // multipart, but without a "file" field
	mw := multipart.NewWriter(&form)
	mw.WriteField("image", "a.png")
	mw.Close()
	req, _ := http.NewRequest("POST", api, &form)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if res, err := c.Do(req); err != nil || res.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("no file field: %v %v", res, err)
	} else {
		res.Body.Close()
	}
	for _, p := range []string{"/uploads/", path.Dir(u), "/uploads/nope.png"} {
		if res, _ := get(t, anon, ts.URL+p); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
	}
}
