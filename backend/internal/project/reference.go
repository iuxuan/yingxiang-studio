package project

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
	"github.com/jackc/pgx/v5"
)

const maxReferenceBytes = 8 << 20

type CharacterVersion struct {
	ID                string `json:"id"`
	ImageID           string `json:"imageId"`
	TurnaroundImageID string `json:"turnaroundImageId,omitempty"`
	FrontImageID      string `json:"frontImageId,omitempty"`
	LeftImageID       string `json:"leftImageId,omitempty"`
	BackImageID       string `json:"backImageId,omitempty"`
	RightImageID      string `json:"rightImageId,omitempty"`
	Name              string `json:"name"`
	Appearance        string `json:"appearance"`
	Costume           string `json:"costume"`
	Traits            string `json:"traits"`
}

type ReferenceSelection struct {
	CharacterID string `json:"characterId"`
	VersionID   string `json:"versionId"`
	View        string `json:"view,omitempty"`
	SingleView  bool   `json:"singleView,omitempty"`
}

type ReferenceCrop struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

func cropReference(picture image.Image, crop *ReferenceCrop) (image.Image, error) {
	if crop == nil {
		return picture, nil
	}
	bounds := picture.Bounds()
	if crop.X < 0 || crop.Y < 0 || crop.Width < 15 || crop.Height < 15 ||
		crop.Width > bounds.Dx() || crop.Height > bounds.Dy() ||
		crop.X > bounds.Dx()-crop.Width || crop.Y > bounds.Dy()-crop.Height ||
		crop.Width > crop.Height*16 || crop.Height > crop.Width*16 {
		return nil, errors.New("裁切范围须位于参考图中，宽高至少 15 像素，宽高比须在 1:16 到 16:1 之间。")
	}
	result := image.NewRGBA(image.Rect(0, 0, crop.Width, crop.Height))
	draw.Draw(result, result.Bounds(), picture, bounds.Min.Add(image.Pt(crop.X, crop.Y)), draw.Src)
	return result, nil
}

func ReferenceViewFor(panel Panel) string {
	if panel.ReferenceView != "" {
		return panel.ReferenceView
	}
	for _, group := range []struct {
		view  string
		words []string
	}{
		{"BACK", []string{"背面", "正后方", "身后", "后方跟拍"}},
		{"LEFT", []string{"左侧面", "左侧近景", "左侧取景"}},
		{"RIGHT", []string{"右侧面", "右侧近景", "右侧取景"}},
	} {
		for _, word := range group.words {
			if strings.Contains(panel.Angle, word) {
				return group.view
			}
		}
	}
	return "FRONT"
}

func (v CharacterVersion) bodyImage(view string) string {
	switch view {
	case "FRONT":
		return v.FrontImageID
	case "LEFT":
		return v.LeftImageID
	case "BACK":
		return v.BackImageID
	case "RIGHT":
		return v.RightImageID
	default:
		return v.TurnaroundImageID
	}
}

func (s Store) referencePath(owner, projectID, characterID, imageID string) string {
	return filepath.Join(s.ReferenceRoot, owner, projectID, characterID, imageID+".jpg")
}

func findCharacter(d Draft, id string) (Character, bool) {
	for _, ch := range d.Characters {
		if ch.ID == id {
			return ch, true
		}
	}
	return Character{}, false
}

func registerReferences(r *gin.Engine, auth *identity.Handler, store Store) {
	if !store.hasReferences() {
		return
	}
	blobs := store.blobStore()
	upload := func(characterScope bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 12<<20)
			var input struct {
				ProjectID   string         `json:"projectId"`
				CharacterID string         `json:"characterId"`
				Image       string         `json:"image"`
				Crop        *ReferenceCrop `json:"crop,omitempty"`
			}
			if c.ShouldBindJSON(&input) != nil || !validID(input.ProjectID) || (characterScope && !validID(input.CharacterID)) || (!characterScope && input.CharacterID != "") {
				c.JSON(400, gin.H{"error": "参考图请求不正确。"})
				return
			}
			owner := identity.CurrentUser(c).ID
			draft, err := store.Get(c.Request.Context(), owner, input.ProjectID)
			if err != nil {
				respondError(c, err)
				return
			}
			if characterScope {
				if _, exists := findCharacter(draft, input.CharacterID); !exists {
					c.JSON(404, gin.H{"error": "请先保存该角色所在的项目。"})
					return
				}
			}
			prefix, encoded, ok := strings.Cut(input.Image, ",")
			if !ok || !oneOf(prefix, "data:image/jpeg;base64", "data:image/png;base64") || len(encoded) > base64.StdEncoding.EncodedLen(maxReferenceBytes) {
				c.JSON(400, gin.H{"error": "请选择不超过 8 MiB 的 PNG 或 JPEG。"})
				return
			}
			data, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil || len(data) > maxReferenceBytes {
				c.JSON(400, gin.H{"error": "参考图无法读取或超过 8 MiB。"})
				return
			}
			config, format, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil || !oneOf(format, "png", "jpeg") || config.Width < 15 || config.Height < 15 ||
				config.Width > 4096 || config.Height > 4096 || config.Width > config.Height*16 || config.Height > config.Width*16 {
				c.JSON(422, gin.H{"error": "参考图须为 15–4096 像素的 PNG 或 JPEG，宽高比须在 1:16 到 16:1 之间。"})
				return
			}
			picture, _, err := image.Decode(bytes.NewReader(data))
			if err != nil {
				c.JSON(422, gin.H{"error": "图片无法完整解码。"})
				return
			}
			picture, err = cropReference(picture, input.Crop)
			if err != nil {
				c.JSON(422, gin.H{"error": err.Error()})
				return
			}
			var jpegData bytes.Buffer
			if jpeg.Encode(&jpegData, picture, &jpeg.Options{Quality: 90}) != nil || jpegData.Len() > maxReferenceBytes {
				c.JSON(422, gin.H{"error": "参考图编码后太大，请缩小图片。"})
				return
			}
			id := uuid.NewString()
			key := referenceKey(owner, input.ProjectID, input.CharacterID, id)
			if !characterScope {
				key = anchorImageKey(owner, input.ProjectID, id)
			}
			if err := blobs.Put(c.Request.Context(), key, "image/jpeg", jpegData.Bytes()); err != nil {
				c.JSON(503, gin.H{"error": "参考图未能保存，请稍后再试。"})
				return
			}
			c.JSON(201, gin.H{"id": id})
		}
	}
	r.POST("/api/character-references", auth.RequireUser(true), upload(true))
	r.POST("/api/generation-anchors", auth.RequireUser(true), upload(false))
	r.GET("/api/generation-anchors/:accountID/:projectID/:id", auth.RequireUser(false), func(c *gin.Context) {
		projectID, id := c.Param("projectID"), c.Param("id")
		if !validID(projectID) || !validID(id) {
			c.Status(http.StatusNotFound)
			return
		}
		data, err := blobs.Get(c.Request.Context(), anchorImageKey(identity.CurrentUser(c).ID, projectID, id))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				c.Status(http.StatusNotFound)
				return
			}
			c.Status(http.StatusServiceUnavailable)
			return
		}
		c.Data(http.StatusOK, "image/jpeg", data)
	})

	r.GET("/api/character-references/:accountID/:projectID/:characterID/:id", auth.RequireUser(false), func(c *gin.Context) {
		projectID, characterID, id := c.Param("projectID"), c.Param("characterID"), c.Param("id")
		if !validID(projectID) || !validID(characterID) || !validID(id) {
			c.Status(http.StatusNotFound)
			return
		}
		data, err := blobs.Get(c.Request.Context(), referenceKey(identity.CurrentUser(c).ID, projectID, characterID, id))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				c.Status(http.StatusNotFound)
				return
			}
			c.Status(http.StatusServiceUnavailable)
			return
		}
		c.Data(http.StatusOK, "image/jpeg", data)
	})
}

var (
	ErrMissingReferenceFile  = errors.New("角色参考图不存在，请重新选择图片。")
	ErrVersionHistoryChanged = errors.New("已保存的角色版本不能改写，请确认新版本。")
)

func (s Store) validateReferenceHistory(ctx context.Context, tx pgx.Tx, owner string, draft Draft, create bool) error {
	blobs := s.blobStore()
	for _, anchor := range draft.Anchors {
		if !s.hasReferences() {
			return ErrMissingReferenceFile
		}
		if exists, err := blobs.Exists(ctx, anchorImageKey(owner, draft.ID, anchor.ImageID)); err != nil || !exists {
			return ErrMissingReferenceFile
		}
	}
	oldVersions := map[string][]CharacterVersion{}
	if !create {
		rows, err := tx.Query(ctx, `SELECT id::text, content FROM comic_character WHERE project_id=$1`, draft.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var data []byte
			var ch Character
			if err := rows.Scan(&id, &data); err != nil {
				return err
			}
			if err := json.Unmarshal(data, &ch); err != nil {
				return err
			}
			if len(ch.Versions) > 0 {
				oldVersions[id] = ch.Versions
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	for _, ch := range draft.Characters {
		previous := oldVersions[ch.ID]
		delete(oldVersions, ch.ID)
		if len(ch.Versions) < len(previous) {
			return ErrVersionHistoryChanged
		}
		for index, version := range ch.Versions {
			if index < len(previous) {
				if version != previous[index] {
					return ErrVersionHistoryChanged
				}
				continue
			}
			if !s.hasReferences() {
				return ErrMissingReferenceFile
			}
			for _, imageID := range []string{version.ImageID, version.TurnaroundImageID, version.FrontImageID, version.LeftImageID, version.BackImageID, version.RightImageID} {
				if imageID == "" {
					continue
				}
				if exists, err := blobs.Exists(ctx, referenceKey(owner, draft.ID, ch.ID, imageID)); err != nil || !exists {
					return ErrMissingReferenceFile
				}
			}
		}
	}
	if len(oldVersions) > 0 {
		return ErrVersionHistoryChanged
	}
	return nil
}

var ErrReferenceMismatch = errors.New("role reference mismatch")

// ResolveReferences loads only the selected versions in the saved project, in the
// same order as the numbered image references in the submitted prompt.
func (s Store) ResolveReferences(ctx context.Context, owner, projectID, panelID string, selections []ReferenceSelection) ([]string, error) {
	if !s.hasReferences() || !validID(projectID) || !validID(panelID) || len(selections) > 2 {
		return nil, ErrReferenceMismatch
	}
	draft, err := s.Get(ctx, owner, projectID)
	if err != nil {
		return nil, err
	}
	return s.resolveCharacterReferences(ctx, draft, owner, projectID, panelID, selections)
}

func (s Store) resolveCharacterReferences(ctx context.Context, draft Draft, owner, projectID, panelID string, selections []ReferenceSelection) ([]string, error) {
	blobs := s.blobStore()
	cast := map[string]bool{}
	foundPanel := false
	var selectedPanel Panel
	for _, panel := range draft.Panels {
		if panel.ID == panelID {
			foundPanel = true
			selectedPanel = panel
			for _, id := range panel.CharacterIDs {
				cast[id] = true
			}
			break
		}
	}
	if !foundPanel {
		return nil, ErrReferenceMismatch
	}
	images := make([]string, 0, 2*len(selections))
	for _, selection := range selections {
		ch, found := findCharacter(draft, selection.CharacterID)
		if !found || !cast[ch.ID] || ch.ActiveVersionID != selection.VersionID {
			return nil, ErrReferenceMismatch
		}
		delete(cast, ch.ID)
		found = false
		for _, version := range ch.Versions {
			if version.ID != selection.VersionID {
				continue
			}
			bodyID := version.TurnaroundImageID
			imageIDs := []string{version.ImageID, bodyID}
			if version.FrontImageID != "" {
				if selection.View != ReferenceViewFor(selectedPanel) || selection.SingleView != (selection.View != "FRONT") {
					return nil, ErrReferenceMismatch
				}
				bodyID = version.bodyImage(selection.View)
				imageIDs = []string{version.ImageID, bodyID}
				if selection.SingleView {
					imageIDs = []string{bodyID}
				}
			} else if selection.View != "" || selection.SingleView {
				return nil, ErrReferenceMismatch
			}
			for _, imageID := range imageIDs {
				if imageID == "" {
					continue
				}
				data, err := blobs.Get(ctx, referenceKey(owner, projectID, ch.ID, imageID))
				if err != nil || len(data) > maxReferenceBytes {
					return nil, ErrReferenceMismatch
				}
				images = append(images, "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(data))
			}
			found = true
			break
		}
		if !found {
			return nil, ErrReferenceMismatch
		}
	}
	for characterID := range cast {
		ch, _ := findCharacter(draft, characterID)
		if ch.ActiveVersionID != "" {
			return nil, ErrReferenceMismatch
		}
	}
	return images, nil
}
