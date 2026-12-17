package project

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
	"github.com/iuxuan/yingxiang-studio/backend/internal/storage"
	"github.com/jackc/pgx/v5"
)

const (
	backupFormatVersion        = 1
	maxBackupUploadBytes       = 64 << 20 // 64 MiB compressed zip upload
	maxBackupUncompressedBytes = 80 << 20 // 80 MiB total extracted bytes
	maxBackupEntries           = 200
	maxBackupPanelImageBytes   = 12 << 20
)

type BackupAssetEntry struct {
	Kind        string `json:"kind"` // character_reference | anchor | panel_image
	CharacterID string `json:"characterId,omitempty"`
	ImageID     string `json:"imageId"`
	Extension   string `json:"extension"`
	Path        string `json:"path"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
}

type BackupManifest struct {
	FormatVersion   int                `json:"formatVersion"`
	ExportedAt      string             `json:"exportedAt"`
	SourceProjectID string             `json:"sourceProjectId"`
	SourceVersion   int64              `json:"sourceVersion"`
	Title           string             `json:"title"`
	Assets          []BackupAssetEntry `json:"assets"`
	MissingAssets   []string           `json:"missingAssets,omitempty"`
}

type ImportResult struct {
	Project         Draft  `json:"project"`
	ImportedAssets  int    `json:"importedAssets"`
	SourceProjectID string `json:"sourceProjectId"`
	SourceVersion   int64  `json:"sourceVersion"`
}

type DeleteProjectReport struct {
	Deleted               bool   `json:"deleted"`
	ProjectID             string `json:"projectId"`
	RemovedReferenceFiles int    `json:"removedReferenceFiles"`
	RemovedPanelImages    int    `json:"removedPanelImages"`
	Note                  string `json:"note"`
}

type DeleteResourceReport struct {
	Project      Draft  `json:"project"`
	RemovedFiles int    `json:"removedFiles"`
	Note         string `json:"note"`
}

func (s Store) findPanelImage(ctx context.Context, owner, imageID string) ([]byte, string, bool, error) {
	if !s.hasPanelImages() || !validID(imageID) {
		return nil, "", false, nil
	}
	blobs := s.blobStore()
	for _, ext := range []string{".jpg", ".png"} {
		data, err := blobs.Get(ctx, panelImageKey(owner, imageID, ext))
		if err == nil {
			return data, ext, true, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, "", false, err
		}
	}
	return nil, "", false, nil
}

// ExportBackup builds a portable ZIP archive containing draft.json, manifest.json (with SHA-256),
// and all associated character references, scene/prop anchors, and panel images owned by the user.
func (s Store) ExportBackup(ctx context.Context, owner, projectID string) ([]byte, BackupManifest, error) {
	if !validID(projectID) {
		return nil, BackupManifest{}, ErrNotFound
	}
	draft, err := s.Get(ctx, owner, projectID)
	if err != nil {
		return nil, BackupManifest{}, err
	}

	blobs := s.blobStore()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	manifest := BackupManifest{
		FormatVersion:   backupFormatVersion,
		ExportedAt:      time.Now().UTC().Format(time.RFC3339),
		SourceProjectID: draft.ID,
		SourceVersion:   draft.Version,
		Title:           draft.Title,
		Assets:          []BackupAssetEntry{},
	}

	seenPaths := map[string]bool{}
	addFile := func(zipPath string, data []byte) error {
		w, err := zw.Create(zipPath)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	addLoadedAsset := func(kind, characterID, imageID, ext, zipPath string, data []byte) error {
		if seenPaths[zipPath] {
			return nil
		}
		seenPaths[zipPath] = true
		if err := addFile(zipPath, data); err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		manifest.Assets = append(manifest.Assets, BackupAssetEntry{
			Kind:        kind,
			CharacterID: characterID,
			ImageID:     imageID,
			Extension:   ext,
			Path:        zipPath,
			SHA256:      hex.EncodeToString(sum[:]),
			Size:        int64(len(data)),
		})
		return nil
	}
	addAsset := func(kind, characterID, imageID, ext, zipPath, blobKey string) error {
		if seenPaths[zipPath] {
			return nil
		}
		data, err := blobs.Get(ctx, blobKey)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				seenPaths[zipPath] = true
				manifest.MissingAssets = append(manifest.MissingAssets, zipPath)
				return nil
			}
			return err
		}
		return addLoadedAsset(kind, characterID, imageID, ext, zipPath, data)
	}

	// 1) Character reference images across ALL saved versions.
	if s.hasReferences() {
		for _, ch := range draft.Characters {
			for _, v := range ch.Versions {
				for _, imgID := range []string{v.ImageID, v.TurnaroundImageID, v.FrontImageID, v.LeftImageID, v.BackImageID, v.RightImageID} {
					if !validID(imgID) {
						continue
					}
					zipPath := path.Join("assets", "character-references", ch.ID, imgID+".jpg")
					if err := addAsset("character_reference", ch.ID, imgID, ".jpg", zipPath, referenceKey(owner, draft.ID, ch.ID, imgID)); err != nil {
						_ = zw.Close()
						return nil, BackupManifest{}, err
					}
				}
			}
		}

		// 2) Scene & prop anchor images (both active anchors and historical snapshots on panels).
		anchorIDs := map[string]bool{}
		for _, anchor := range draft.Anchors {
			if validID(anchor.ImageID) {
				anchorIDs[anchor.ImageID] = true
			}
		}
		for _, p := range draft.Panels {
			for _, img := range []*GeneratedImage{p.GeneratedImage, p.PreviousImage} {
				if img == nil {
					continue
				}
				for _, snap := range img.Anchors {
					if validID(snap.ImageID) {
						anchorIDs[snap.ImageID] = true
					}
				}
			}
		}
		for imgID := range anchorIDs {
			zipPath := path.Join("assets", "anchors", imgID+".jpg")
			if err := addAsset("anchor", "", imgID, ".jpg", zipPath, anchorImageKey(owner, draft.ID, imgID)); err != nil {
				_ = zw.Close()
				return nil, BackupManifest{}, err
			}
		}
	}

	// 3) Adopted and previous panel images.
	if s.hasPanelImages() {
		panelImgs := map[string]bool{}
		for _, p := range draft.Panels {
			if p.GeneratedImage != nil && validID(p.GeneratedImage.ID) {
				panelImgs[p.GeneratedImage.ID] = true
			}
			if p.PreviousImage != nil && validID(p.PreviousImage.ID) {
				panelImgs[p.PreviousImage.ID] = true
			}
		}
		for imgID := range panelImgs {
			data, ext, ok, findErr := s.findPanelImage(ctx, owner, imgID)
			if findErr != nil {
				_ = zw.Close()
				return nil, BackupManifest{}, findErr
			}
			if !ok {
				manifest.MissingAssets = append(manifest.MissingAssets, path.Join("assets", "panel-images", imgID))
				continue
			}
			zipPath := path.Join("assets", "panel-images", imgID+ext)
			if err := addLoadedAsset("panel_image", "", imgID, ext, zipPath, data); err != nil {
				_ = zw.Close()
				return nil, BackupManifest{}, err
			}
		}
	}

	draftBytes, err := json.MarshalIndent(draft, "", "  ")
	if err != nil {
		_ = zw.Close()
		return nil, BackupManifest{}, err
	}
	if err := addFile("draft.json", draftBytes); err != nil {
		_ = zw.Close()
		return nil, BackupManifest{}, err
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		_ = zw.Close()
		return nil, BackupManifest{}, err
	}
	if err := addFile("manifest.json", manifestBytes); err != nil {
		_ = zw.Close()
		return nil, BackupManifest{}, err
	}
	if err := zw.Close(); err != nil {
		return nil, BackupManifest{}, err
	}
	return buf.Bytes(), manifest, nil
}

func safeZipPath(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") {
		return false
	}
	cleaned := path.Clean(name)
	if cleaned != name || cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return false
	}
	return true
}

func writeAssetAtomic(target string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".backup-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func validateImageBytes(data []byte, maxBytes int, allowPNG bool) (string, error) {
	if len(data) == 0 || len(data) > maxBytes {
		return "", fmt.Errorf("%w: 图片体积超出限制", ErrInvalidBackup)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("%w: 备份中的图片格式无效", ErrInvalidBackup)
	}
	if format != "jpeg" && (!allowPNG || format != "png") {
		return "", fmt.Errorf("%w: 不支持的图片编码 %s", ErrInvalidBackup, format)
	}
	if cfg.Width < 15 || cfg.Height < 15 || cfg.Width > 4096 || cfg.Height > 4096 ||
		cfg.Width > cfg.Height*16 || cfg.Height > cfg.Width*16 {
		return "", fmt.Errorf("%w: 图片尺寸或宽高比超出允许范围", ErrInvalidBackup)
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return "", fmt.Errorf("%w: 备份中的图片文件已损坏", ErrInvalidBackup)
	}
	return format, nil
}

// ImportBackup validates a ZIP backup (zip-slip, zip-bomb, SHA-256, image decoding, draft schema),
// rewrites project and panel-image IDs for clean isolation, writes assets atomically, and persists in PostgreSQL.
func (s Store) ImportBackup(ctx context.Context, owner string, archiveBytes []byte) (ImportResult, error) {
	if !validID(owner) {
		return ImportResult{}, ErrNotFound
	}
	zr, err := zip.NewReader(bytes.NewReader(archiveBytes), int64(len(archiveBytes)))
	if err != nil {
		return ImportResult{}, fmt.Errorf("%w: 无法解析 ZIP 备份包", ErrInvalidBackup)
	}
	if len(zr.File) == 0 || len(zr.File) > maxBackupEntries {
		return ImportResult{}, fmt.Errorf("%w: 备份文件条目数量超出限制", ErrInvalidBackup)
	}

	files := make(map[string][]byte, len(zr.File))
	var totalUncompressed int64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !safeZipPath(f.Name) {
			return ImportResult{}, fmt.Errorf("%w: 备份包含非法路径", ErrInvalidBackup)
		}
		if _, dup := files[f.Name]; dup {
			return ImportResult{}, fmt.Errorf("%w: 备份包含重复文件路径", ErrInvalidBackup)
		}
		rc, err := f.Open()
		if err != nil {
			return ImportResult{}, fmt.Errorf("%w: 无法读取备份内容", ErrInvalidBackup)
		}
		remaining := maxBackupUncompressedBytes - totalUncompressed
		if remaining < 0 {
			_ = rc.Close()
			return ImportResult{}, fmt.Errorf("%w: 解压总体积超出限制", ErrInvalidBackup)
		}
		data, readErr := io.ReadAll(io.LimitReader(rc, remaining+1))
		_ = rc.Close()
		if readErr != nil {
			return ImportResult{}, fmt.Errorf("%w: 读取备份内容失败", ErrInvalidBackup)
		}
		totalUncompressed += int64(len(data))
		if totalUncompressed > maxBackupUncompressedBytes {
			return ImportResult{}, fmt.Errorf("%w: 解压总体积超出 80 MiB 限制", ErrInvalidBackup)
		}
		files[f.Name] = data
	}

	manifestRaw, ok := files["manifest.json"]
	if !ok {
		return ImportResult{}, fmt.Errorf("%w: 缺少 manifest.json", ErrInvalidBackup)
	}
	draftRaw, ok := files["draft.json"]
	if !ok {
		return ImportResult{}, fmt.Errorf("%w: 缺少 draft.json", ErrInvalidBackup)
	}

	var manifest BackupManifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil || manifest.FormatVersion != backupFormatVersion {
		return ImportResult{}, fmt.Errorf("%w: 不支持的备份清单格式或版本", ErrInvalidBackup)
	}
	draft, err := decodeDraft(draftRaw)
	if err != nil {
		return ImportResult{}, fmt.Errorf("%w: draft.json 格式不正确", ErrInvalidBackup)
	}
	if err := draft.Validate(); err != nil {
		return ImportResult{}, fmt.Errorf("%w: %s", ErrInvalidBackup, err.Error())
	}

	// Verify every declared asset exists, matches SHA-256, and decodes cleanly as a valid image.
	type verifiedAsset struct {
		entry BackupAssetEntry
		data  []byte
		ext   string
	}
	verified := make([]verifiedAsset, 0, len(manifest.Assets))
	seenAssetPaths := map[string]bool{}
	panelIDMap := map[string]string{}

	for _, entry := range manifest.Assets {
		if !safeZipPath(entry.Path) || seenAssetPaths[entry.Path] || !validID(entry.ImageID) {
			return ImportResult{}, fmt.Errorf("%w: 清单中的资源条目无效", ErrInvalidBackup)
		}
		seenAssetPaths[entry.Path] = true
		data, exists := files[entry.Path]
		if !exists {
			return ImportResult{}, fmt.Errorf("%w: 缺少清单声明的图片文件 %s", ErrInvalidBackup, entry.Path)
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != strings.ToLower(strings.TrimSpace(entry.SHA256)) {
			return ImportResult{}, fmt.Errorf("%w: 图片校验和不一致（文件可能已损坏或被篡改）", ErrInvalidBackup)
		}
		switch entry.Kind {
		case "character_reference":
			if !validID(entry.CharacterID) {
				return ImportResult{}, fmt.Errorf("%w: 角色参考图缺少有效角色 ID", ErrInvalidBackup)
			}
			if _, err := validateImageBytes(data, maxReferenceBytes, false); err != nil {
				return ImportResult{}, err
			}
			verified = append(verified, verifiedAsset{entry: entry, data: data, ext: ".jpg"})
		case "anchor":
			if _, err := validateImageBytes(data, maxReferenceBytes, false); err != nil {
				return ImportResult{}, err
			}
			verified = append(verified, verifiedAsset{entry: entry, data: data, ext: ".jpg"})
		case "panel_image":
			format, err := validateImageBytes(data, maxBackupPanelImageBytes, true)
			if err != nil {
				return ImportResult{}, err
			}
			ext := ".jpg"
			if format == "png" {
				ext = ".png"
			}
			if _, ok := panelIDMap[entry.ImageID]; !ok {
				panelIDMap[entry.ImageID] = uuid.NewString()
			}
			verified = append(verified, verifiedAsset{entry: entry, data: data, ext: ext})
		default:
			return ImportResult{}, fmt.Errorf("%w: 未知的资源类型 %s", ErrInvalidBackup, entry.Kind)
		}
	}

	// Assign fresh project ID & rewritten panel image IDs so imports never collide across accounts/projects.
	newProjectID := uuid.NewString()
	draft.ID = newProjectID
	draft.Version = 1
	for i := range draft.Panels {
		if draft.Panels[i].GeneratedImage != nil {
			if mapped, ok := panelIDMap[draft.Panels[i].GeneratedImage.ID]; ok {
				draft.Panels[i].GeneratedImage.ID = mapped
			}
		}
		if draft.Panels[i].PreviousImage != nil {
			if mapped, ok := panelIDMap[draft.Panels[i].PreviousImage.ID]; ok {
				draft.Panels[i].PreviousImage.ID = mapped
			}
		}
	}

	// Write assets atomically to storage with full rollback on error.
	blobs := s.blobStore()
	writtenPanelKeys := []string{}
	hasRefWrites := false
	rollbackStorage := func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if hasRefWrites && s.hasReferences() {
			_, _ = blobs.DeletePrefix(cleanupCtx, path.Join(storage.NamespaceReferences, owner, newProjectID))
		}
		for _, k := range writtenPanelKeys {
			_, _ = blobs.Delete(cleanupCtx, k)
		}
	}

	writtenCount := 0
	for _, item := range verified {
		switch item.entry.Kind {
		case "character_reference":
			if !s.hasReferences() {
				continue
			}
			targetKey := referenceKey(owner, newProjectID, item.entry.CharacterID, item.entry.ImageID)
			if err := blobs.Put(ctx, targetKey, "image/jpeg", item.data); err != nil {
				rollbackStorage()
				return ImportResult{}, err
			}
			hasRefWrites = true
			writtenCount++
		case "anchor":
			if !s.hasReferences() {
				continue
			}
			targetKey := anchorImageKey(owner, newProjectID, item.entry.ImageID)
			if err := blobs.Put(ctx, targetKey, "image/jpeg", item.data); err != nil {
				rollbackStorage()
				return ImportResult{}, err
			}
			hasRefWrites = true
			writtenCount++
		case "panel_image":
			if !s.hasPanelImages() {
				continue
			}
			mappedID := panelIDMap[item.entry.ImageID]
			targetKey := panelImageKey(owner, mappedID, item.ext)
			ct := "image/jpeg"
			if item.ext == ".png" {
				ct = "image/png"
			}
			if err := blobs.Put(ctx, targetKey, ct, item.data); err != nil {
				rollbackStorage()
				return ImportResult{}, err
			}
			writtenPanelKeys = append(writtenPanelKeys, targetKey)
			writtenCount++
		}
	}

	saved, err := s.Save(ctx, owner, draft, true)
	if err != nil {
		rollbackStorage()
		return ImportResult{}, err
	}
	return ImportResult{
		Project:         saved,
		ImportedAssets:  writtenCount,
		SourceProjectID: manifest.SourceProjectID,
		SourceVersion:   manifest.SourceVersion,
	}, nil
}

func countAndRemoveDir(dir string) int {
	if dir == "" {
		return 0
	}
	removed := 0
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			removed++
		}
		return nil
	})
	if err := os.RemoveAll(dir); err != nil {
		return 0
	}
	return removed
}

// DeleteProject removes an owned project from PostgreSQL and cleans up its character references,
// scene/prop anchors, and any panel images not referenced by remaining projects of the owner.
func (s Store) DeleteProject(ctx context.Context, owner, projectID string) (DeleteProjectReport, error) {
	if !validID(owner) || !validID(projectID) {
		return DeleteProjectReport{}, ErrNotFound
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return DeleteProjectReport{}, err
	}
	defer tx.Rollback(context.Background())

	draft, err := read(ctx, tx, owner, projectID)
	if err != nil {
		return DeleteProjectReport{}, err
	}

	panelImageCandidates := map[string]bool{}
	for _, p := range draft.Panels {
		if p.GeneratedImage != nil && validID(p.GeneratedImage.ID) {
			panelImageCandidates[p.GeneratedImage.ID] = true
		}
		if p.PreviousImage != nil && validID(p.PreviousImage.ID) {
			panelImageCandidates[p.PreviousImage.ID] = true
		}
	}

	// Guard against deleting a project with an actively executing job; collect candidate images from jobs table if present.
	var hasJobsTable bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass('generation_job') IS NOT NULL`).Scan(&hasJobsTable); err != nil {
		return DeleteProjectReport{}, err
	}
	if hasJobsTable {
		var runningCount int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*)::int
			FROM generation_job
			WHERE owner_id = $1 AND project_id = $2 AND status IN ('RUNNING', 'CANCEL_REQUESTED')`,
			owner, projectID).Scan(&runningCount); err != nil {
			return DeleteProjectReport{}, err
		}
		if runningCount > 0 {
			return DeleteProjectReport{}, ErrProjectBusy
		}
		rows, err := tx.Query(ctx, `
			SELECT result_image->>'id'
			FROM generation_job
			WHERE owner_id = $1 AND project_id = $2 AND result_image IS NOT NULL`, owner, projectID)
		if err != nil {
			return DeleteProjectReport{}, err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err == nil && validID(id) {
				panelImageCandidates[id] = true
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return DeleteProjectReport{}, err
		}
	}

	tag, err := tx.Exec(ctx, `DELETE FROM comic_project WHERE owner_id = $1 AND id = $2`, owner, projectID)
	if err != nil {
		return DeleteProjectReport{}, err
	}
	if tag.RowsAffected() == 0 {
		return DeleteProjectReport{}, ErrNotFound
	}

	// Keep any panel image ID still referenced by another remaining project of this owner.
	if len(panelImageCandidates) > 0 {
		rows, err := tx.Query(ctx, `
			SELECT p.content
			FROM comic_panel p
			JOIN comic_project c ON c.id = p.project_id
			WHERE c.owner_id = $1`, owner)
		if err != nil {
			return DeleteProjectReport{}, err
		}
		for rows.Next() {
			var raw []byte
			var panel Panel
			if err := rows.Scan(&raw); err == nil && json.Unmarshal(raw, &panel) == nil {
				if panel.GeneratedImage != nil {
					delete(panelImageCandidates, panel.GeneratedImage.ID)
				}
				if panel.PreviousImage != nil {
					delete(panelImageCandidates, panel.PreviousImage.ID)
				}
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return DeleteProjectReport{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return DeleteProjectReport{}, err
	}

	blobs := s.blobStore()
	removedRefs := 0
	if s.hasReferences() {
		removedRefs, _ = blobs.DeletePrefix(ctx, path.Join(storage.NamespaceReferences, owner, projectID))
	}
	removedPanels := 0
	if s.hasPanelImages() {
		for imgID := range panelImageCandidates {
			for _, ext := range []string{".jpg", ".png"} {
				if ok, err := blobs.Delete(ctx, panelImageKey(owner, imgID, ext)); err == nil && ok {
					removedPanels++
				}
			}
		}
	}

	return DeleteProjectReport{
		Deleted:               true,
		ProjectID:             projectID,
		RemovedReferenceFiles: removedRefs,
		RemovedPanelImages:    removedPanels,
		Note:                  "已从数据库与存储层删除项目、角色参考照、场景道具图及未复用的分镜图片；若历史曾发往第三方生成服务，供应商侧留存遵循其服务政策。",
	}, nil
}

// DeleteCharacterReferences permanently deletes uploaded reference photos and saved versions for one character,
// while preserving the comic story and already generated panel images.
func (s Store) DeleteCharacterReferences(ctx context.Context, owner, projectID, characterID string) (DeleteResourceReport, error) {
	if !validID(owner) || !validID(projectID) || !validID(characterID) {
		return DeleteResourceReport{}, ErrNotFound
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return DeleteResourceReport{}, err
	}
	defer tx.Rollback(context.Background())

	draft, err := read(ctx, tx, owner, projectID)
	if err != nil {
		return DeleteResourceReport{}, err
	}

	found := false
	for i := range draft.Characters {
		if draft.Characters[i].ID == characterID {
			draft.Characters[i].Versions = nil
			draft.Characters[i].ActiveVersionID = ""
			found = true
			break
		}
	}
	if !found {
		return DeleteResourceReport{}, ErrNotFound
	}

	for i := range draft.Panels {
		for _, img := range []*GeneratedImage{draft.Panels[i].GeneratedImage, draft.Panels[i].PreviousImage} {
			if img == nil || len(img.References) == 0 {
				continue
			}
			kept := make([]ReferenceSelection, 0, len(img.References))
			for _, ref := range img.References {
				if ref.CharacterID != characterID {
					kept = append(kept, ref)
				}
			}
			img.References = kept
		}
	}

	if err := bumpAndPersistProject(ctx, tx, owner, draft); err != nil {
		return DeleteResourceReport{}, err
	}
	saved, err := read(ctx, tx, owner, projectID)
	if err != nil {
		return DeleteResourceReport{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return DeleteResourceReport{}, err
	}

	removed := 0
	if s.hasReferences() {
		removed, _ = s.blobStore().DeletePrefix(ctx, path.Join(storage.NamespaceReferences, owner, projectID, characterID))
	}
	return DeleteResourceReport{
		Project:      saved,
		RemovedFiles: removed,
		Note:         "已从存储层与项目记录中删除该角色的参考照与版本历史；已生成的分镜图片与剧本文字保持不变。",
	}, nil
}

// DeleteAnchor removes a scene/prop anchor from the project and deletes its image file from disk.
func (s Store) DeleteAnchor(ctx context.Context, owner, projectID, anchorID string) (DeleteResourceReport, error) {
	if !validID(owner) || !validID(projectID) || !validID(anchorID) {
		return DeleteResourceReport{}, ErrNotFound
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return DeleteResourceReport{}, err
	}
	defer tx.Rollback(context.Background())

	draft, err := read(ctx, tx, owner, projectID)
	if err != nil {
		return DeleteResourceReport{}, err
	}

	removedImageID := ""
	keptAnchors := make([]GenerationAnchor, 0, len(draft.Anchors))
	for _, anchor := range draft.Anchors {
		if anchor.ID == anchorID {
			removedImageID = anchor.ImageID
			continue
		}
		keptAnchors = append(keptAnchors, anchor)
	}
	if removedImageID == "" {
		return DeleteResourceReport{}, ErrNotFound
	}
	draft.Anchors = keptAnchors

	stillUsed := false
	for _, anchor := range draft.Anchors {
		if anchor.ImageID == removedImageID {
			stillUsed = true
			break
		}
	}

	for i := range draft.Panels {
		if len(draft.Panels[i].AnchorReferences) == 0 {
			continue
		}
		kept := make([]AnchorSelection, 0, len(draft.Panels[i].AnchorReferences))
		for _, sel := range draft.Panels[i].AnchorReferences {
			if sel.AnchorID != anchorID {
				kept = append(kept, sel)
			}
		}
		draft.Panels[i].AnchorReferences = kept
	}

	if err := bumpAndPersistProject(ctx, tx, owner, draft); err != nil {
		return DeleteResourceReport{}, err
	}
	saved, err := read(ctx, tx, owner, projectID)
	if err != nil {
		return DeleteResourceReport{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return DeleteResourceReport{}, err
	}

	removed := 0
	if s.hasReferences() && !stillUsed && validID(removedImageID) {
		if ok, err := s.blobStore().Delete(ctx, anchorImageKey(owner, projectID, removedImageID)); err == nil && ok {
			removed = 1
		}
	}
	return DeleteResourceReport{
		Project:      saved,
		RemovedFiles: removed,
		Note:         "已删除该场景/道具参考图及各分镜的选用状态；已生成的分镜图片保持不变。",
	}, nil
}

func bumpAndPersistProject(ctx context.Context, tx pgx.Tx, owner string, draft Draft) error {
	tag, err := tx.Exec(ctx, `
		UPDATE comic_project
		SET title = $3, settings = $4, version = version + 1, updated_at = clock_timestamp()
		WHERE owner_id = $1 AND id = $2 AND version = $5`,
		owner, draft.ID, draft.Title, settings(draft), draft.Version)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return contents(ctx, tx, draft)
}

func registerBackupAndDeletion(r *gin.Engine, auth *identity.Handler, store Store) {
	r.GET("/api/projects/:id/backup", auth.RequireUser(false), func(c *gin.Context) {
		projectID := c.Param("id")
		archive, manifest, err := store.ExportBackup(c.Request.Context(), identity.CurrentUser(c).ID, projectID)
		if err != nil {
			respondError(c, err)
			return
		}
		filename := fmt.Sprintf("yingxiang-backup-%s-v%d.zip", projectID[:8], manifest.SourceVersion)
		c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		c.Header("X-Backup-Assets", fmt.Sprintf("%d", len(manifest.Assets)))
		c.Data(http.StatusOK, "application/zip", archive)
	})

	r.POST("/api/projects/import", auth.RequireUploadUser(), func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBackupUploadBytes+(64<<10))
		if err := c.Request.ParseMultipartForm(4 << 20); err != nil {
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "项目备份包不能超过 64 MiB。"})
				return
			}
			c.JSON(http.StatusBadRequest, gin.H{"error": "无法读取备份上传表单。"})
			return
		}
		form := c.Request.MultipartForm
		defer form.RemoveAll()
		files := form.File["archive"]
		if len(files) != 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请选择一个 .zip 完整项目备份包。"})
			return
		}
		if files[0].Size > maxBackupUploadBytes {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "项目备份包不能超过 64 MiB。"})
			return
		}
		fh, err := files[0].Open()
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无法打开上传的备份包。"})
			return
		}
		defer fh.Close()
		data, err := io.ReadAll(io.LimitReader(fh, maxBackupUploadBytes+1))
		if err != nil || len(data) > maxBackupUploadBytes {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "项目备份包体积过大或读取失败。"})
			return
		}
		result, err := store.ImportBackup(c.Request.Context(), identity.CurrentUser(c).ID, data)
		if err != nil {
			if errors.Is(err, ErrInvalidBackup) || errors.Is(err, ErrMissingReferenceFile) {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
				return
			}
			respondError(c, err)
			return
		}
		c.JSON(http.StatusCreated, result)
	})

	r.DELETE("/api/projects/:id", auth.RequireUser(true), func(c *gin.Context) {
		report, err := store.DeleteProject(c.Request.Context(), identity.CurrentUser(c).ID, c.Param("id"))
		if err != nil {
			if errors.Is(err, ErrProjectBusy) {
				c.JSON(http.StatusConflict, gin.H{"error": "该项目仍有进行中的后台生成任务，请等待完成后再删除。"})
				return
			}
			respondError(c, err)
			return
		}
		c.JSON(http.StatusOK, report)
	})

	r.DELETE("/api/projects/:id/characters/:characterID/references", auth.RequireUser(true), func(c *gin.Context) {
		report, err := store.DeleteCharacterReferences(c.Request.Context(), identity.CurrentUser(c).ID, c.Param("id"), c.Param("characterID"))
		if err != nil {
			respondError(c, err)
			return
		}
		c.JSON(http.StatusOK, report)
	})

	r.DELETE("/api/projects/:id/anchors/:anchorID", auth.RequireUser(true), func(c *gin.Context) {
		report, err := store.DeleteAnchor(c.Request.Context(), identity.CurrentUser(c).ID, c.Param("id"), c.Param("anchorID"))
		if err != nil {
			respondError(c, err)
			return
		}
		c.JSON(http.StatusOK, report)
	})
}
