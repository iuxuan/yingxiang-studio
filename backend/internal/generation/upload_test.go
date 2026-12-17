package generation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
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
	"github.com/iuxuan/yingxiang-studio/backend/internal/project"
	"github.com/iuxuan/yingxiang-studio/backend/internal/storage"
	"golang.org/x/crypto/bcrypt"
)

type uploadSessions struct {
	identity.Store
	sessions map[string]identity.Session
}

func (s uploadSessions) FindSession(_ context.Context, hash string) (identity.Session, error) {
	session, ok := s.sessions[hash]
	if !ok {
		return identity.Session{}, identity.ErrNotFound
	}
	return session, nil
}

func TestUploadRequiresOwnedSavedPanelAndPreservesImage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const origin = "http://127.0.0.1:4173"
	const csrf = "test-csrf"
	owner, other := identity.User{ID: uuid.NewString()}, identity.User{ID: uuid.NewString()}
	tokens := []string{strings.Repeat("a", 43), strings.Repeat("b", 43)}
	sessions := uploadSessions{sessions: make(map[string]identity.Session)}
	for i, user := range []*identity.User{&owner, &other} {
		sum := sha256.Sum256([]byte(tokens[i]))
		sessions.sessions[hex.EncodeToString(sum[:])] = identity.Session{User: user, CSRF: csrf}
	}
	handler, err := identity.NewHandler(sessions, identity.Options{Origin: origin, Cost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	router := handler.Router()
	projectID, panelID := uuid.NewString(), uuid.NewString()
	root := t.TempDir()
	getProject := func(_ context.Context, ownerID, id string) (project.Draft, error) {
		if ownerID != owner.ID || id != projectID {
			return project.Draft{}, project.ErrNotFound
		}
		return project.Draft{ID: projectID, Panels: []project.Panel{{ID: panelID}}}, nil
	}
	router.POST("/api/panel-images/upload", handler.RequireUploadUser(), uploadPanelImage(getProject, storage.NewLocalStore("", root)))
	var pngData bytes.Buffer
	if err = png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 32, 24))); err != nil {
		t.Fatal(err)
	}
	upload := func(account, token, csrfToken, panel string, data []byte, want int) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		for name, value := range map[string]string{"projectId": projectID, "panelId": panel} {
			if err := writer.WriteField(name, value); err != nil {
				t.Fatal(err)
			}
		}
		part, err := writer.CreateFormFile("image", "candidate.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(data); err != nil {
			t.Fatal(err)
		}
		if err = writer.Close(); err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, "/api/panel-images/upload", &body)
		request.Header.Set("Origin", origin)
		request.Header.Set("Content-Type", writer.FormDataContentType())
		request.Header.Set("X-Account-ID", account)
		request.Header.Set("X-XSRF-TOKEN", csrfToken)
		if token != "" {
			request.AddCookie(&http.Cookie{Name: identity.CookieName, Value: token})
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != want {
			t.Fatalf("got %d want %d: %s", response.Code, want, response.Body.String())
		}
		return response
	}
	upload(owner.ID, "", csrf, panelID, pngData.Bytes(), 401)
	upload(owner.ID, tokens[0], "wrong", panelID, pngData.Bytes(), 403)
	upload(owner.ID, tokens[1], csrf, panelID, pngData.Bytes(), 409)
	upload(other.ID, tokens[1], csrf, panelID, pngData.Bytes(), 404)
	upload(owner.ID, tokens[0], csrf, uuid.NewString(), pngData.Bytes(), 404)
	upload(owner.ID, tokens[0], csrf, panelID, []byte("invalid PNG"), 422)
	response := upload(owner.ID, tokens[0], csrf, panelID, pngData.Bytes(), 201)
	var result project.GeneratedImage
	if err = json.Unmarshal(response.Body.Bytes(), &result); err != nil || !canonicalID(result.ID) || result.Source != "upload" {
		t.Fatalf("unexpected upload result: %s (%v)", response.Body.String(), err)
	}
	saved, err := os.ReadFile(filepath.Join(root, owner.ID, result.ID+".png"))
	if err != nil || !bytes.Equal(saved, pngData.Bytes()) {
		t.Fatalf("PNG bytes did not survive upload: %v", err)
	}
}
