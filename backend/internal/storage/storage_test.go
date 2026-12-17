package storage

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
)

type fakeS3Server struct {
	mu      sync.Mutex
	bucket  string
	objects map[string][]byte
}

func newFakeS3Server(t *testing.T, bucket string) (*httptest.Server, *fakeS3Server) {
	t.Helper()
	srv := &fakeS3Server{
		bucket:  bucket,
		objects: map[string][]byte{},
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=test-ak/") || r.Header.Get("X-Amz-Date") == "" || r.Header.Get("X-Amz-Content-Sha256") == "" {
			http.Error(w, "missing SigV4 headers", http.StatusForbidden)
			return
		}
		trimmed := strings.TrimPrefix(r.URL.Path, "/")
		bucketPart, keyPart, hasKey := strings.Cut(trimmed, "/")
		if bucketPart != srv.bucket {
			http.NotFound(w, r)
			return
		}

		srv.mu.Lock()
		defer srv.mu.Unlock()

		if !hasKey || keyPart == "" {
			if r.Method != http.MethodGet || r.URL.Query().Get("list-type") != "2" {
				http.Error(w, "unsupported bucket operation", http.StatusBadRequest)
				return
			}
			prefix := r.URL.Query().Get("prefix")
			keys := make([]string, 0, len(srv.objects))
			for k := range srv.objects {
				if strings.HasPrefix(k, prefix) {
					keys = append(keys, k)
				}
			}
			sort.Strings(keys)
			type content struct {
				Key string `xml:"Key"`
			}
			type respXML struct {
				XMLName     xml.Name  `xml:"ListBucketResult"`
				IsTruncated bool      `xml:"IsTruncated"`
				Contents    []content `xml:"Contents"`
			}
			out := respXML{}
			for _, k := range keys {
				out.Contents = append(out.Contents, content{Key: k})
			}
			w.Header().Set("Content-Type", "application/xml")
			_ = xml.NewEncoder(w).Encode(out)
			return
		}

		switch r.Method {
		case http.MethodPut:
			data, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			srv.objects[keyPart] = data
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			data, ok := srv.objects[keyPart]
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		case http.MethodHead:
			if _, ok := srv.objects[keyPart]; !ok {
				http.NotFound(w, r)
				return
			}
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			delete(srv.objects, keyPart)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "unsupported method", http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(ts.Close)
	return ts, srv
}

func runBlobStoreContract(t *testing.T, store BlobStore) {
	t.Helper()
	ctx := context.Background()
	if err := store.CheckReady(ctx); err != nil {
		t.Fatalf("CheckReady failed: %v", err)
	}

	refKey := "character-references/owner-1/proj-1/char-1/img-1.jpg"
	anchorKey := "character-references/owner-1/proj-1/_anchors/anc-1.jpg"
	panelKey := "panel-images/owner-1/panel-1.jpg"

	if exists, err := store.Exists(ctx, refKey); err != nil || exists {
		t.Fatalf("expected missing key before Put, got exists=%v err=%v", exists, err)
	}
	if _, err := store.Get(ctx, refKey); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist on missing Get, got %v", err)
	}

	payload := []byte("fake-jpeg-bytes-12345")
	if err := store.Put(ctx, refKey, "image/jpeg", payload); err != nil {
		t.Fatalf("Put refKey: %v", err)
	}
	if err := store.Put(ctx, anchorKey, "image/jpeg", []byte("anchor-bytes")); err != nil {
		t.Fatalf("Put anchorKey: %v", err)
	}
	if err := store.Put(ctx, panelKey, "image/jpeg", []byte("panel-bytes")); err != nil {
		t.Fatalf("Put panelKey: %v", err)
	}

	if exists, err := store.Exists(ctx, refKey); err != nil || !exists {
		t.Fatalf("Exists after Put = %v, err=%v", exists, err)
	}
	got, err := store.Get(ctx, refKey)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("Get mismatch: got=%q err=%v", got, err)
	}

	removed, err := store.Delete(ctx, panelKey)
	if err != nil || !removed {
		t.Fatalf("Delete existing = %v, err=%v", removed, err)
	}
	removedAgain, err := store.Delete(ctx, panelKey)
	if err != nil || removedAgain {
		t.Fatalf("Delete missing = %v, err=%v", removedAgain, err)
	}

	count, err := store.DeletePrefix(ctx, "character-references/owner-1/proj-1")
	if err != nil || count != 2 {
		t.Fatalf("DeletePrefix count = %d (want 2), err=%v", count, err)
	}
	if exists, err := store.Exists(ctx, refKey); err != nil || exists {
		t.Fatalf("expected refKey removed after DeletePrefix, exists=%v err=%v", exists, err)
	}

	// Path traversal rejection.
	for _, bad := range []string{"", "../secret", "/etc/passwd", "panel-images/../../escape"} {
		if err := store.Put(ctx, bad, "image/jpeg", payload); err == nil {
			t.Fatalf("expected traversal key %q to be rejected", bad)
		}
	}
}

func TestLocalStoreContract(t *testing.T) {
	local := NewLocalStore(t.TempDir(), t.TempDir())
	runBlobStoreContract(t, local)
}

func TestS3StoreContractAndEnvGuard(t *testing.T) {
	ts, fake := newFakeS3Server(t, "yingxiang-r2")
	s3Store, err := NewS3Store(S3Config{
		Endpoint:        ts.URL,
		Bucket:          "yingxiang-r2",
		Region:          "auto",
		AccessKeyID:     "test-ak",
		SecretAccessKey: "test-sk",
		KeyPrefix:       "prod",
		ForcePathStyle:  true,
	})
	if err != nil {
		t.Fatalf("NewS3Store failed: %v", err)
	}
	runBlobStoreContract(t, s3Store)

	fake.mu.Lock()
	leftover := len(fake.objects)
	fake.mu.Unlock()
	if leftover != 0 {
		t.Fatalf("expected 0 leftover S3 objects, got %d", leftover)
	}

	t.Setenv("S3_ENDPOINT", ts.URL)
	t.Setenv("S3_BUCKET", "")
	t.Setenv("S3_ACCESS_KEY_ID", "")
	t.Setenv("S3_SECRET_ACCESS_KEY", "")
	if _, err := FromEnv(t.TempDir(), t.TempDir()); err == nil {
		t.Fatal("expected partial S3 configuration to fail fast")
	}

	if got := inferS3Region("https://s3.us-west-004.backblazeb2.com", ""); got != "us-west-004" {
		t.Fatalf("inferS3Region Backblaze empty = %q, want us-west-004", got)
	}
	if got := inferS3Region("https://s3.eu-central-003.backblazeb2.com", "auto"); got != "eu-central-003" {
		t.Fatalf("inferS3Region Backblaze auto = %q, want eu-central-003", got)
	}
	if got := inferS3Region("https://acct.r2.cloudflarestorage.com", ""); got != "auto" {
		t.Fatalf("inferS3Region R2 = %q, want auto", got)
	}
}
