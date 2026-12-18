package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	maxPhotoSize   = 5 << 20 // 5 MB
	photoURLPrefix = "/uploads/"
	// seedPhotoDir holds the bundled default photos; relative to the working dir (/home/app in the image).
	seedPhotoDir = "seed-photos"
)

var (
	photoTypes   = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}
	photoNameRe  = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	errPhotoSize = &apiError{Status: http.StatusRequestEntityTooLarge, Msg: "photo must be at most 5 MB"}
)

// PUT /api/places/{id}/photo — owner only; multipart/form-data with a "photo" file (JPEG, PNG or WebP, ≤ 5 MB).
// Replaces the previous photo.
func (a *app) setPlacePhoto(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	place, err := a.loadOwnedPlace(r, id)
	if err != nil {
		fail(w, err)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxPhotoSize+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, errPhotoSize)
			return
		}
		fail(w, badRequest("expected multipart/form-data with a \"photo\" file"))
		return
	}
	file, header, err := r.FormFile("photo")
	if err != nil {
		fail(w, unprocessable(fieldErrors{"photo": "is required"}))
		return
	}
	defer file.Close()
	if header.Size > maxPhotoSize {
		fail(w, errPhotoSize)
		return
	}

	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	ext := photoTypes[http.DetectContentType(head[:n])]
	if ext == "" {
		fail(w, unprocessable(fieldErrors{"photo": "must be a JPEG, PNG or WebP image"}))
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		fail(w, err)
		return
	}

	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		fail(w, err)
		return
	}
	name := fmt.Sprintf("%d-%s%s", id, hex.EncodeToString(suffix), ext)
	if err := a.saveFile(name, file); err != nil {
		fail(w, err)
		return
	}
	if _, err := a.db.Exec(ctx, `UPDATE places SET photo = $2 WHERE id = $1`, id, name); err != nil {
		a.removePhotoFile(photoURLPrefix + name)
		fail(w, err)
		return
	}
	a.removePhotoFile(place.PhotoURL)

	p, err := a.getPlace(ctx, id)
	respond(w, http.StatusOK, p, err)
}

// DELETE /api/places/{id}/photo
func (a *app) deletePlacePhoto(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	place, err := a.loadOwnedPlace(r, id)
	if err != nil {
		fail(w, err)
		return
	}
	if place.PhotoURL == "" {
		fail(w, notFound("photo"))
		return
	}
	if _, err := a.db.Exec(r.Context(), `UPDATE places SET photo = '' WHERE id = $1`, id); err != nil {
		fail(w, err)
		return
	}
	a.removePhotoFile(place.PhotoURL)
	w.WriteHeader(http.StatusNoContent)
}

// GET /uploads/{name}
func (a *app) servePhoto(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	path := filepath.Join(a.uploadDir, name)
	if !photoNameRe.MatchString(name) || strings.Contains(name, "..") {
		writeError(w, http.StatusNotFound, "photo not found")
		return
	}
	if st, err := os.Stat(path); err != nil || st.IsDir() {
		writeError(w, http.StatusNotFound, "photo not found")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable") // file names are unique
	http.ServeFile(w, r, path)
}

func (a *app) saveFile(name string, src io.Reader) error {
	dst, err := os.OpenFile(filepath.Join(a.uploadDir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		os.Remove(dst.Name())
		return err
	}
	return dst.Close()
}

// applyDefaultPhotos copies the bundled default photos into the uploads folder and points the matching
// curated places at them. It only fills empty photos of seed places (owner_id IS NULL) and never overwrites
// existing files, so it is safe to run on every start.
func (a *app) applyDefaultPhotos(ctx context.Context, srcDir string) error {
	for file, place := range defaultPhotos {
		if err := a.copyDefaultPhoto(filepath.Join(srcDir, file), file); err != nil {
			log.Printf("default photo %s skipped: %v", file, err)
			continue
		}
		if _, err := a.db.Exec(ctx,
			`UPDATE places SET photo = $1 WHERE name = $2 AND photo = '' AND owner_id IS NULL`,
			file, place); err != nil {
			return fmt.Errorf("default photo %s: %w", file, err)
		}
	}
	return nil
}

// copyDefaultPhoto copies src into the uploads folder as name, unless a file with that name already exists.
func (a *app) copyDefaultPhoto(src, name string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := a.saveFile(name, f); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return nil
}

// removePhotoFile deletes the file behind a photo URL; failures are only logged.
func (a *app) removePhotoFile(photoURL string) {
	name := strings.TrimPrefix(photoURL, photoURLPrefix)
	if photoURL == "" || !photoNameRe.MatchString(name) {
		return
	}
	if err := os.Remove(filepath.Join(a.uploadDir, name)); err != nil && !os.IsNotExist(err) {
		log.Printf("remove photo %s: %v", name, err)
	}
}
