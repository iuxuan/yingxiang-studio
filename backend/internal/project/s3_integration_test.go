package project

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
	"github.com/iuxuan/yingxiang-studio/backend/internal/storage"
	"golang.org/x/crypto/bcrypt"
)

func newMockR2Store(t *testing.T) (*storage.S3Store, func() int) {
	t.Helper()
	var mu sync.Mutex
	objects := map[string][]byte{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			http.Error(w, "unauthorized", http.StatusForbidden)
			return
		}
		trimmed := strings.TrimPrefix(r.URL.Path, "/")
		bkt, key, hasKey := strings.Cut(trimmed, "/")
		if bkt != "r2-comic" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if !hasKey || key == "" {
			prefix := r.URL.Query().Get("prefix")
			keys := []string{}
			for k := range objects {
				if strings.HasPrefix(k, prefix) {
					keys = append(keys, k)
				}
			}
			sort.Strings(keys)
			type item struct {
				Key string `xml:"Key"`
			}
			type listOut struct {
				XMLName  xml.Name `xml:"ListBucketResult"`
				Contents []item   `xml:"Contents"`
			}
			out := listOut{}
			for _, k := range keys {
				out.Contents = append(out.Contents, item{Key: k})
			}
			_ = xml.NewEncoder(w).Encode(out)
			return
		}
		switch r.Method {
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			objects[key] = b
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			b, ok := objects[key]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(b)
		case http.MethodHead:
			if _, ok := objects[key]; !ok {
				http.NotFound(w, r)
				return
			}
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			delete(objects, key)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(ts.Close)

	s3, err := storage.NewS3Store(storage.S3Config{
		Endpoint:        ts.URL,
		Bucket:          "r2-comic",
		Region:          "auto",
		AccessKeyID:     "r2-ak",
		SecretAccessKey: "r2-sk",
		KeyPrefix:       "yingxiang",
		ForcePathStyle:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s3, func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(objects)
	}
}

func TestS3BackedProjectReferencesBackupAndCleanup(t *testing.T) {
	pool := poolForTest(t)
	s3Store, objectCount := newMockR2Store(t)

	gin.SetMode(gin.TestMode)
	h, err := identity.NewHandler(identity.PostgresStore{Pool: pool}, identity.Options{Origin: origin, Cost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	r := h.Router()
	// Intentionally leave ReferenceRoot and PanelImageRoot empty to verify pure stateless container mode!
	store := Store{Pool: pool, Assets: s3Store}
	Register(r, h, store)

	alice := register(t, r, "s3_alice")
	draft := fixture(t)
	draft.ID = uuid.NewString()
	saved := readDraft(t, call(r, alice, http.MethodPost, "/api/projects", draft))

	// Upload character reference via HTTP API -> persists directly in mock R2!
	jpegBytes := encodeTestJPEG(t, color.RGBA{R: 220, G: 120, B: 60, A: 255})
	refRes := call(r, alice, http.MethodPost, "/api/character-references", map[string]any{
		"projectId":   saved.ID,
		"characterId": saved.Characters[0].ID,
		"image":       "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpegBytes),
	})
	if refRes.Code != http.StatusCreated {
		t.Fatalf("upload reference status = %d: %s", refRes.Code, refRes.Body.String())
	}
	var uploaded struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(refRes.Body.Bytes(), &uploaded)

	// Save character version & panel image backed purely by S3.
	panelID := uuid.NewString()
	if err := s3Store.Put(t.Context(), panelImageKey(alice.User.ID, panelID, ".jpg"), "image/jpeg", jpegBytes); err != nil {
		t.Fatal(err)
	}
	verID := uuid.NewString()
	saved.Characters[0].Versions = []CharacterVersion{{
		ID:         verID,
		ImageID:    uploaded.ID,
		Name:       saved.Characters[0].Name,
		Appearance: "长发",
		Costume:    "制服",
		Traits:     "相机",
	}}
	saved.Characters[0].ActiveVersionID = verID
	saved.Panels[0].GeneratedImage = &GeneratedImage{ID: panelID, Source: "ark"}

	saved = readDraft(t, call(r, alice, http.MethodPut, "/api/projects/"+saved.ID+"/draft", saved))

	// Fetch reference image back over HTTP from S3.
	getRef := call(r, alice, http.MethodGet, "/api/character-references/"+alice.User.ID+"/"+saved.ID+"/"+saved.Characters[0].ID+"/"+uploaded.ID, nil)
	if getRef.Code != http.StatusOK || len(getRef.Body.Bytes()) == 0 {
		t.Fatalf("GET reference from S3 failed: status=%d len=%d", getRef.Code, len(getRef.Body.Bytes()))
	}

	// Export ZIP backup from S3 and import into a second user account.
	exportRes := call(r, alice, http.MethodGet, "/api/projects/"+saved.ID+"/backup", nil)
	if exportRes.Code != http.StatusOK || !bytes.HasPrefix(exportRes.Body.Bytes(), []byte("PK")) {
		t.Fatalf("export backup from S3 failed: status=%d", exportRes.Code)
	}

	bob := register(t, r, "s3_bob")
	importRes := uploadArchive(r, bob, exportRes.Body.Bytes(), "s3-backup.zip")
	if importRes.Code != http.StatusCreated {
		t.Fatalf("import backup into S3 failed: status=%d body=%s", importRes.Code, importRes.Body.String())
	}

	if objectCount() != 4 {
		t.Fatalf("expected 4 objects in S3 (2 for alice + 2 imported for bob), got %d", objectCount())
	}

	// Deleting alice's project cleans up her S3 objects without touching bob's objects.
	delRes := call(r, alice, http.MethodDelete, "/api/projects/"+saved.ID, nil)
	if delRes.Code != http.StatusOK {
		t.Fatalf("delete project failed: status=%d body=%s", delRes.Code, delRes.Body.String())
	}
	if objectCount() != 2 {
		t.Fatalf("expected 2 objects remaining in S3 after deleting alice's project, got %d", objectCount())
	}
}
