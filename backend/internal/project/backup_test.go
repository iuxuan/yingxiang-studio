package project

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
	"github.com/iuxuan/yingxiang-studio/backend/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func encodeTestJPEG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encodeTestPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func routerWithRoots(t *testing.T, pool *pgxpool.Pool, refRoot, panelRoot string) (http.Handler, Store) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h, err := identity.NewHandler(identity.PostgresStore{Pool: pool}, identity.Options{Origin: origin, Cost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	r := h.Router()
	store := Store{Pool: pool, ReferenceRoot: refRoot, PanelImageRoot: panelRoot}
	Register(r, h, store)
	return r, store
}

func uploadArchive(r http.Handler, a actor, archiveBytes []byte, filename string) *httptest.ResponseRecorder {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, _ := mw.CreateFormFile("archive", filename)
	_, _ = part.Write(archiveBytes)
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/projects/import", &body)
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-XSRF-TOKEN", a.CSRF)
	req.Header.Set("X-Account-ID", a.User.ID)
	if a.Cookie != nil {
		req.AddCookie(a.Cookie)
	}
	out := httptest.NewRecorder()
	r.ServeHTTP(out, req)
	return out
}

func TestBackupExportImportCrossAccountIsolationAndDeletion(t *testing.T) {
	pool := poolForTest(t)
	refRoot := t.TempDir()
	panelRoot := t.TempDir()
	r, store := routerWithRoots(t, pool, refRoot, panelRoot)

	alice := register(t, r, "alice_backup")
	bob := register(t, r, "bob_backup")

	draft := fixture(t)
	draft.ID = uuid.NewString()
	saved := readDraft(t, call(r, alice, "POST", "/api/projects", draft))

	// Populate character references (head + turnaround + 4 views), one anchor, and panel images (JPEG + PNG).
	charID := saved.Characters[0].ID
	ver := CharacterVersion{
		ID:                uuid.NewString(),
		ImageID:           uuid.NewString(),
		TurnaroundImageID: uuid.NewString(),
		FrontImageID:      uuid.NewString(),
		LeftImageID:       uuid.NewString(),
		BackImageID:       uuid.NewString(),
		RightImageID:      uuid.NewString(),
		Name:              saved.Characters[0].Name,
		Appearance:        saved.Characters[0].Appearance,
		Costume:           saved.Characters[0].Costume,
		Traits:            saved.Characters[0].Traits,
	}
	jpegA := encodeTestJPEG(t, color.RGBA{220, 120, 40, 255})
	jpegB := encodeTestJPEG(t, color.RGBA{40, 120, 220, 255})
	pngC := encodeTestPNG(t, color.RGBA{60, 180, 90, 255})

	for _, imgID := range []string{ver.ImageID, ver.TurnaroundImageID, ver.FrontImageID, ver.LeftImageID, ver.BackImageID, ver.RightImageID} {
		if err := writeAssetAtomic(store.referencePath(alice.User.ID, saved.ID, charID, imgID), jpegA); err != nil {
			t.Fatal(err)
		}
	}
	anchor := GenerationAnchor{
		ID:          uuid.NewString(),
		Kind:        "PROP",
		Name:        "复古银黑相机",
		ImageID:     uuid.NewString(),
		Description: "银色机身，棕色背带",
	}
	if err := writeAssetAtomic(store.anchorImagePath(alice.User.ID, saved.ID, anchor.ImageID), jpegB); err != nil {
		t.Fatal(err)
	}

	genImgID := uuid.NewString()
	prevImgID := uuid.NewString()
	if err := writeAssetAtomic(filepath.Join(panelRoot, alice.User.ID, genImgID+".jpg"), jpegA); err != nil {
		t.Fatal(err)
	}
	if err := writeAssetAtomic(filepath.Join(panelRoot, alice.User.ID, prevImgID+".png"), pngC); err != nil {
		t.Fatal(err)
	}

	saved.Characters[0].Versions = []CharacterVersion{ver}
	saved.Characters[0].ActiveVersionID = ver.ID
	saved.Anchors = []GenerationAnchor{anchor}
	saved.Panels[0].AnchorReferences = []AnchorSelection{{AnchorID: anchor.ID, Visibility: "VISIBLE"}}
	saved.Panels[0].GeneratedImage = &GeneratedImage{
		ID:         genImgID,
		Source:     "mock",
		References: []ReferenceSelection{{CharacterID: charID, VersionID: ver.ID, View: "FRONT"}},
		Anchors:    []AnchorSnapshot{{ID: anchor.ID, Kind: anchor.Kind, Name: anchor.Name, ImageID: anchor.ImageID, Description: anchor.Description, Visibility: "VISIBLE"}},
	}
	saved.Panels[0].PreviousImage = &GeneratedImage{ID: prevImgID, Source: "upload"}
	saved = readDraft(t, call(r, alice, "PUT", "/api/projects/"+saved.ID+"/draft", saved))

	// Bob cannot export Alice's project -> 404.
	status(t, call(r, bob, "GET", "/api/projects/"+saved.ID+"/backup", nil), 404)

	// Alice exports full ZIP backup.
	expRes := call(r, alice, "GET", "/api/projects/"+saved.ID+"/backup", nil)
	status(t, expRes, 200)
	if !strings.Contains(expRes.Header().Get("Content-Type"), "application/zip") {
		t.Fatalf("expected application/zip, got %q", expRes.Header().Get("Content-Type"))
	}
	archiveBytes := expRes.Body.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(archiveBytes), int64(len(archiveBytes)))
	if err != nil {
		t.Fatalf("exported backup is not valid zip: %v", err)
	}
	// Expect: manifest.json + draft.json + 6 character refs + 1 anchor + 2 panel images = 11 files.
	if len(zr.File) != 11 {
		t.Fatalf("expected 11 zip entries, got %d", len(zr.File))
	}

	// Bob imports Alice's backup into his own isolated account -> 201 with brand-new project ID & rewritten panel image IDs!
	impRes := uploadArchive(r, bob, archiveBytes, "alice-backup.zip")
	status(t, impRes, 201)
	var imported ImportResult
	if err := json.Unmarshal(impRes.Body.Bytes(), &imported); err != nil {
		t.Fatal(err)
	}
	if imported.ImportedAssets != 9 || imported.SourceProjectID != saved.ID || imported.Project.ID == saved.ID {
		t.Fatalf("unexpected import result: %#v", imported)
	}
	if imported.Project.Panels[0].GeneratedImage.ID == genImgID || imported.Project.Panels[0].PreviousImage.ID == prevImgID {
		t.Fatal("panel image IDs must be rewritten on import to preserve isolation")
	}

	// Verify Bob's imported character reference, anchor, and panel images exist on disk under Bob's account and serve 200!
	status(t, call(r, bob, "GET", "/api/character-references/"+bob.User.ID+"/"+imported.Project.ID+"/"+charID+"/"+ver.ImageID, nil), 200)
	status(t, call(r, bob, "GET", "/api/generation-anchors/"+bob.User.ID+"/"+imported.Project.ID+"/"+anchor.ImageID, nil), 200)
	if _, err := os.Stat(filepath.Join(panelRoot, bob.User.ID, imported.Project.Panels[0].GeneratedImage.ID+".jpg")); err != nil {
		t.Fatalf("expected rewritten JPEG panel image for bob: %v", err)
	}
	if _, err := os.Stat(filepath.Join(panelRoot, bob.User.ID, imported.Project.Panels[0].PreviousImage.ID+".png")); err != nil {
		t.Fatalf("expected rewritten PNG panel image for bob: %v", err)
	}
	// Alice cannot read or delete Bob's imported copy -> 404.
	status(t, call(r, alice, "GET", "/api/projects/"+imported.Project.ID, nil), 404)
	status(t, call(r, alice, "DELETE", "/api/projects/"+imported.Project.ID, nil), 404)

	// Controlled deletion 1: Delete character references only (preserves story & panel adopted image).
	delCharRes := call(r, alice, "DELETE", "/api/projects/"+saved.ID+"/characters/"+charID+"/references", nil)
	status(t, delCharRes, 200)
	var charReport DeleteResourceReport
	if err := json.Unmarshal(delCharRes.Body.Bytes(), &charReport); err != nil {
		t.Fatal(err)
	}
	if charReport.RemovedFiles != 6 || len(charReport.Project.Characters[0].Versions) != 0 || charReport.Project.Characters[0].ActiveVersionID != "" {
		t.Fatalf("unexpected char ref deletion report: %#v", charReport)
	}
	if charReport.Project.Panels[0].GeneratedImage == nil || charReport.Project.Panels[0].GeneratedImage.ID != genImgID {
		t.Fatal("deleting character references must keep adopted panel image intact")
	}
	// Deleted reference photo now returns 404!
	status(t, call(r, alice, "GET", "/api/character-references/"+alice.User.ID+"/"+saved.ID+"/"+charID+"/"+ver.ImageID, nil), 404)

	// Controlled deletion 2: Delete anchor image & selection.
	delAnchorRes := call(r, alice, "DELETE", "/api/projects/"+saved.ID+"/anchors/"+anchor.ID, nil)
	status(t, delAnchorRes, 200)
	var anchorReport DeleteResourceReport
	if err := json.Unmarshal(delAnchorRes.Body.Bytes(), &anchorReport); err != nil {
		t.Fatal(err)
	}
	if anchorReport.RemovedFiles != 1 || len(anchorReport.Project.Anchors) != 0 || len(anchorReport.Project.Panels[0].AnchorReferences) != 0 {
		t.Fatalf("unexpected anchor deletion report: %#v", anchorReport)
	}
	status(t, call(r, alice, "GET", "/api/generation-anchors/"+alice.User.ID+"/"+saved.ID+"/"+anchor.ImageID, nil), 404)

	// Controlled deletion 3: Delete Alice's project completely -> removes DB rows + panel images on disk!
	delProjRes := call(r, alice, "DELETE", "/api/projects/"+saved.ID, nil)
	status(t, delProjRes, 200)
	var projReport DeleteProjectReport
	if err := json.Unmarshal(delProjRes.Body.Bytes(), &projReport); err != nil {
		t.Fatal(err)
	}
	if !projReport.Deleted || projReport.RemovedPanelImages != 2 {
		t.Fatalf("expected 2 panel images removed on project delete, got %#v", projReport)
	}
	status(t, call(r, alice, "GET", "/api/projects/"+saved.ID, nil), 404)
	if _, err := os.Stat(filepath.Join(panelRoot, alice.User.ID, genImgID+".jpg")); !os.IsNotExist(err) {
		t.Fatal("expected deleted project's panel JPEG removed from disk")
	}
	if _, err := os.Stat(filepath.Join(panelRoot, alice.User.ID, prevImgID+".png")); !os.IsNotExist(err) {
		t.Fatal("expected deleted project's previous PNG removed from disk")
	}

	// Bob's imported copy and all of Bob's files remain 100% intact!
	status(t, call(r, bob, "GET", "/api/projects/"+imported.Project.ID, nil), 200)
	status(t, call(r, bob, "GET", "/api/character-references/"+bob.User.ID+"/"+imported.Project.ID+"/"+charID+"/"+ver.ImageID, nil), 200)
}

func TestBackupImportSecurityRejectionsAndBusyDeleteGuard(t *testing.T) {
	pool := poolForTest(t)
	// Also apply jobs migrations so DeleteProject's active-job guard is tested against real generation_job table!
	for _, sql := range []string{migrations.JobsSQL, migrations.JobQuotaSQL} {
		if _, err := pool.Exec(context.Background(), strings.Split(sql, "-- +goose Down")[0]); err != nil {
			t.Fatal(err)
		}
	}

	refRoot := t.TempDir()
	panelRoot := t.TempDir()
	r, _ := routerWithRoots(t, pool, refRoot, panelRoot)
	alice := register(t, r, "alice_sec_backup")

	// Helper to build custom zip bytes.
	makeZip := func(entries map[string][]byte) []byte {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for name, content := range entries {
			w, err := zw.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write(content)
		}
		_ = zw.Close()
		return buf.Bytes()
	}

	d := fixture(t)
	d.ID = uuid.NewString()
	draftBytes, _ := json.Marshal(d)
	validJPEG := encodeTestJPEG(t, color.RGBA{100, 100, 100, 255})
	goodSum := sha256.Sum256(validJPEG)

	// 1) Zip-slip traversal path -> 422.
	slipZip := makeZip(map[string][]byte{
		"../evil.txt":   []byte("pwn"),
		"draft.json":    draftBytes,
		"manifest.json": []byte(`{"formatVersion":1,"assets":[]}`),
	})
	status(t, uploadArchive(r, alice, slipZip, "slip.zip"), 422)

	// 2) Tampered SHA-256 checksum -> 422.
	fakeID := uuid.NewString()
	tamperedManifest, _ := json.Marshal(BackupManifest{
		FormatVersion: 1,
		Assets: []BackupAssetEntry{{
			Kind:    "panel_image",
			ImageID: fakeID,
			Path:    "assets/panel-images/" + fakeID + ".jpg",
			SHA256:  strings.Repeat("0", 64),
		}},
	})
	tamperedZip := makeZip(map[string][]byte{
		"draft.json":                           draftBytes,
		"manifest.json":                        tamperedManifest,
		"assets/panel-images/" + fakeID + ".jpg": validJPEG,
	})
	status(t, uploadArchive(r, alice, tamperedZip, "tampered.zip"), 422)

	// 3) Non-image bytes disguised as JPEG even with valid SHA-256 -> 422.
	fakeBytes := []byte("<html>not a jpeg</html>")
	fakeSum := sha256.Sum256(fakeBytes)
	disguisedManifest, _ := json.Marshal(BackupManifest{
		FormatVersion: 1,
		Assets: []BackupAssetEntry{{
			Kind:    "panel_image",
			ImageID: fakeID,
			Path:    "assets/panel-images/" + fakeID + ".jpg",
			SHA256:  hex.EncodeToString(fakeSum[:]),
		}},
	})
	disguisedZip := makeZip(map[string][]byte{
		"draft.json":                           draftBytes,
		"manifest.json":                        disguisedManifest,
		"assets/panel-images/" + fakeID + ".jpg": fakeBytes,
	})
	status(t, uploadArchive(r, alice, disguisedZip, "disguised.zip"), 422)

	// 4) Unsupported formatVersion -> 422.
	badVerManifest, _ := json.Marshal(BackupManifest{
		FormatVersion: 99,
		Assets: []BackupAssetEntry{{
			Kind:    "panel_image",
			ImageID: fakeID,
			Path:    "assets/panel-images/" + fakeID + ".jpg",
			SHA256:  hex.EncodeToString(goodSum[:]),
		}},
	})
	status(t, uploadArchive(r, alice, makeZip(map[string][]byte{
		"draft.json":    draftBytes,
		"manifest.json": badVerManifest,
	}), "badver.zip"), 422)

	// 5) Guard against deleting a project that currently has a RUNNING generation_job -> 409 Conflict!
	saved := readDraft(t, call(r, alice, "POST", "/api/projects", d))
	_, err := pool.Exec(context.Background(), `
		INSERT INTO generation_job(
			id, owner_id, project_id, panel_id, kind, status, stage, progress,
			provider_mode, estimated_cost_fen, cost_status, max_retries,
			idempotency_key, request_hash, input_snapshot
		) VALUES ($1, $2, $3, $4, 'PANEL_RENDER', 'RUNNING', 'RENDERING_MODEL', 55, 'mock', 0, 'ZERO_MOCK', 0, 'busy-key', $5, '{}')`,
		uuid.NewString(), alice.User.ID, saved.ID, saved.Panels[0].ID, strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	status(t, call(r, alice, "DELETE", "/api/projects/"+saved.ID, nil), 409)
}
