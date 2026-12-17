package web

import (
	"net/http"
	"testing"
)

func TestPutHTMLBlockNeedsHTML(t *testing.T) {
	ts, st := testServer(t)
	c := signIn(t, ts)
	for _, body := range []string{`{}`, `{"htm":"<p>x</p>"}`, `{"html":null}`} {
		if code, _ := send(t, c, "PUT", ts.URL+"/api/blocks/1", body); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", body, code)
		}
	}
	if b, err := st.Block(1); err != nil || b.HTML != "<p>First.</p>" {
		t.Fatalf("block changed: %v %v", b, err)
	}
	if code, out := send(t, c, "PUT", ts.URL+"/api/blocks/1", `{"html":""}`); code != http.StatusOK || out["html"] != "" {
		t.Fatalf("explicit empty html: %d %v", code, out)
	}
	if _, err := st.Block(1); err == nil {
		t.Fatal("explicit empty html did not delete the block")
	}
}
