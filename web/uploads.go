package web

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/grillermo/blogllermo/store"
)

// imageTypes are the uploads accepted, by sniffed content type, with the
// extension each is saved under. No SVG: it can carry scripts.
var imageTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/gif":  ".gif",
	"image/webp": ".webp",
	"image/avif": ".avif",
}

// sniffImage is the content type of an accepted image, "" for anything else.
func sniffImage(b []byte) string {
	// net/http does not know AVIF: an ISO-BMFF file whose brand is avif or avis.
	if len(b) >= 12 && string(b[4:8]) == "ftyp" && (string(b[8:12]) == "avif" || string(b[8:12]) == "avis") {
		return "image/avif"
	}
	if ct := http.DetectContentType(b); imageTypes[ct] != "" {
		return ct
	}
	return ""
}

// upload stores one image: multipart field "file" -> {"url"}.
func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	mb := th.Config.Site.UploadMaxMB
	max := int64(mb) << 20
	tooBig := func() {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": fmt.Sprintf("That file is over %d MB.", mb)})
	}
	r.Body = http.MaxBytesReader(w, r.Body, max+1<<20) // room for the multipart headers
	mr, err := r.MultipartReader()
	if err != nil {
		badRequest(w)
		return
	}
	var mbe *http.MaxBytesError
	for {
		part, err := mr.NextPart()
		if errors.As(err, &mbe) {
			tooBig()
			return
		}
		if err != nil {
			unprocessable(w, "Send the image in the form field \"file\".")
			return
		}
		if part.FormName() != "file" {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(part, max+1))
		if errors.As(err, &mbe) || int64(len(b)) > max {
			tooBig()
			return
		}
		if err != nil {
			badRequest(w)
			return
		}
		ct := sniffImage(b)
		if ct == "" {
			writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Only JPEG, PNG, GIF, WebP and AVIF images can be uploaded."})
			return
		}
		u, err := saveUpload(s.UploadsDir, part.FileName(), imageTypes[ct], b, time.Now().In(th.Loc))
		if err != nil {
			s.fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"url": u})
		return
	}
}

// saveUpload writes b to dir/YYYY/MM/<name>-<6 hex><ext>, never over an
// existing file, and returns its URL path.
func saveUpload(dir, filename, ext string, b []byte, now time.Time) (string, error) {
	base := path.Base(strings.ReplaceAll(filename, "\\", "/"))
	name := store.Fold(strings.TrimSuffix(base, path.Ext(base)))
	if len(name) > 60 {
		name = strings.TrimRight(name[:60], "-")
	}
	if name == "" {
		name = "image"
	}
	sub := now.Format("2006/01")
	if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(sub)), 0o755); err != nil {
		return "", err
	}
	for range 5 {
		var rnd [3]byte
		rand.Read(rnd[:])
		rel := sub + "/" + name + "-" + hex.EncodeToString(rnd[:]) + ext
		full := filepath.Join(dir, filepath.FromSlash(rel))
		f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(b)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(full)
			return "", err
		}
		return "/uploads/" + rel, nil
	}
	return "", errors.New("uploads: no free file name after 5 tries")
}

// serveUpload answers /uploads/<path> from UploadsDir. In production Caddy
// serves /uploads/* itself; this is for running the blog locally. Upload
// names never change, so they are cached for good.
func (s *Server) serveUpload(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("path")
	if s.UploadsDir != "" && fs.ValidPath(name) && name != "." {
		if root, err := os.OpenRoot(s.UploadsDir); err == nil {
			defer root.Close()
			if f, err := root.Open(name); err == nil {
				defer f.Close()
				if st, err := f.Stat(); err == nil && st.Mode().IsRegular() {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
					http.ServeContent(w, r, name, st.ModTime(), f)
					return
				}
			}
		}
	}
	if th, ok := s.theme(w); ok {
		s.notFound(w, r, th)
	}
}
