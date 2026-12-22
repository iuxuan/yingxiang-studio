package project

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path"
	"time"

	"github.com/iuxuan/yingxiang-studio/backend/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("project not found")
var ErrConflict = errors.New("revision conflict")
var ErrCreateConflict = errors.New("creation request differs")
var ErrProjectBusy = errors.New("project has active generation job")
var ErrInvalidBackup = errors.New("invalid backup archive")

type Store struct {
	Pool           *pgxpool.Pool
	ReferenceRoot  string
	PanelImageRoot string
	Assets         storage.BlobStore
}

func (s Store) hasReferences() bool {
	return s.Assets != nil || s.ReferenceRoot != ""
}

func (s Store) hasPanelImages() bool {
	return s.Assets != nil || s.PanelImageRoot != ""
}

func (s Store) blobStore() storage.BlobStore {
	if s.Assets != nil {
		return s.Assets
	}
	return storage.NewLocalStore(s.ReferenceRoot, s.PanelImageRoot)
}

func referenceKey(owner, projectID, characterID, imageID string) string {
	return path.Join(storage.NamespaceReferences, owner, projectID, characterID, imageID+".jpg")
}

func anchorImageKey(owner, projectID, imageID string) string {
	return path.Join(storage.NamespaceReferences, owner, projectID, "_anchors", imageID+".jpg")
}

func panelImageKey(owner, imageID, ext string) string {
	return path.Join(storage.NamespacePanelImages, owner, imageID+ext)
}

type Summary struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Version   int64     `json:"version"`
	UpdatedAt time.Time `json:"updatedAt"`
}
type Page struct {
	Projects   []Summary `json:"projects"`
	NextCursor string    `json:"nextCursor"`
}
type Cursor struct {
	At time.Time `json:"at"`
	ID string    `json:"id"`
}

func (s Store) List(ctx context.Context, owner string, after *Cursor) ([]Summary, error) {
	at := time.Now().Add(24 * time.Hour)
	id := "ffffffff-ffff-ffff-ffff-ffffffffffff"
	if after != nil {
		at, id = after.At, after.ID
	}
	rows, err := s.Pool.Query(ctx, `SELECT id::text,title,version,updated_at FROM comic_project WHERE owner_id=$1 AND (updated_at,id)<($2,$3::uuid) ORDER BY updated_at DESC,id DESC LIMIT 51`, owner, at, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Summary{}
	for rows.Next() {
		var row Summary
		if err = rows.Scan(&row.ID, &row.Title, &row.Version, &row.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, row)
	}
	return list, rows.Err()
}
func read(ctx context.Context, tx pgx.Tx, owner, id string) (Draft, error) {
	var d Draft
	var settings []byte
	var updated time.Time
	err := tx.QueryRow(ctx, `SELECT id::text,title,version,settings,updated_at FROM comic_project WHERE owner_id=$1 AND id=$2`, owner, id).Scan(&d.ID, &d.Title, &d.Version, &settings, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	var meta Draft
	if err = json.Unmarshal(settings, &meta); err != nil {
		return d, err
	}
	d.SchemaVersion = 1
	d.UpdatedAt = updated.UTC().Format(time.RFC3339Nano)
	d.StoryBrief = meta.StoryBrief
	d.SamplePreset = meta.SamplePreset
	d.StylePreset = meta.StylePreset
	d.Format = meta.Format
	d.Direction = meta.Direction
	d.Anchors = meta.Anchors
	d.PageTemplates = meta.PageTemplates
	d.Characters = []Character{}
	d.Panels = []Panel{}
	rows, err := tx.Query(ctx, `SELECT content FROM comic_character WHERE project_id=$1 ORDER BY position`, id)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var data []byte
		var c Character
		if err = rows.Scan(&data); err == nil {
			err = json.Unmarshal(data, &c)
		}
		if err != nil {
			rows.Close()
			return d, err
		}
		d.Characters = append(d.Characters, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return d, err
	}
	rows, err = tx.Query(ctx, `SELECT content FROM comic_panel WHERE project_id=$1 ORDER BY position`, id)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var data []byte
		var p Panel
		if err = rows.Scan(&data); err == nil {
			err = json.Unmarshal(data, &p)
		}
		if err != nil {
			return d, err
		}
		d.Panels = append(d.Panels, p)
	}
	return d, rows.Err()
}
func (s Store) Get(ctx context.Context, owner, id string) (Draft, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Draft{}, err
	}
	defer tx.Rollback(context.Background())
	d, err := read(ctx, tx, owner, id)
	if err != nil {
		return d, err
	}
	return d, tx.Commit(ctx)
}
func contents(ctx context.Context, tx pgx.Tx, d Draft) error {
	// The project row is already locked by INSERT/conditional UPDATE. Replace children atomically.
	if _, err := tx.Exec(ctx, `DELETE FROM comic_character WHERE project_id=$1`, d.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM comic_panel WHERE project_id=$1`, d.ID); err != nil {
		return err
	}
	for i, c := range d.Characters {
		data, err := json.Marshal(c)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO comic_character(project_id,id,position,content) VALUES($1,$2,$3,$4)`, d.ID, c.ID, i, data); err != nil {
			return err
		}
	}
	for i, p := range d.Panels {
		data, err := json.Marshal(p)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO comic_panel(project_id,id,position,content) VALUES($1,$2,$3,$4)`, d.ID, p.ID, i, data); err != nil {
			return err
		}
	}
	return nil
}
func settings(d Draft) []byte {
	data, _ := json.Marshal(struct {
		StoryBrief    string             `json:"storyBrief"`
		SamplePreset  string             `json:"samplePreset,omitempty"`
		StylePreset   string             `json:"stylePreset"`
		Format        string             `json:"format"`
		Direction     string             `json:"direction"`
		Anchors       []GenerationAnchor `json:"anchors,omitempty"`
		PageTemplates []string           `json:"pageTemplates,omitempty"`
	}{d.StoryBrief, d.SamplePreset, d.StylePreset, d.Format, d.Direction, d.Anchors, d.PageTemplates})
	return data
}
func (s Store) Save(ctx context.Context, owner string, d Draft, create bool) (Draft, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Draft{}, err
	}
	defer tx.Rollback(context.Background())
	if create {
		data, _ := json.Marshal(d)
		sum := sha256.Sum256(data)
		hash := hex.EncodeToString(sum[:])
		tag, err := tx.Exec(ctx, `INSERT INTO comic_project(id,owner_id,title,version,settings,create_hash) VALUES($1,$2,$3,1,$4,$5) ON CONFLICT(id) DO NOTHING`, d.ID, owner, d.Title, settings(d), hash)
		if err != nil {
			return Draft{}, err
		}
		if tag.RowsAffected() == 0 {
			var original string
			err = tx.QueryRow(ctx, `SELECT create_hash FROM comic_project WHERE owner_id=$1 AND id=$2 FOR UPDATE`, owner, d.ID).Scan(&original)
			if errors.Is(err, pgx.ErrNoRows) {
				return Draft{}, ErrNotFound
			}
			if err != nil {
				return Draft{}, err
			}
			if hash != original {
				return Draft{}, ErrCreateConflict
			}
			current, err := read(ctx, tx, owner, d.ID)
			if err != nil {
				return Draft{}, err
			}
			return current, tx.Commit(ctx)
		}
	} else {
		tag, err := tx.Exec(ctx, `UPDATE comic_project SET title=$3,settings=$4,version=version+1,updated_at=clock_timestamp() WHERE owner_id=$1 AND id=$2 AND version=$5`, owner, d.ID, d.Title, settings(d), d.Version)
		if err != nil {
			return Draft{}, err
		}
		if tag.RowsAffected() == 0 {
			var exists bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM comic_project WHERE owner_id=$1 AND id=$2)`, owner, d.ID).Scan(&exists)
			if err != nil {
				return Draft{}, err
			}
			if !exists {
				return Draft{}, ErrNotFound
			}
			return Draft{}, ErrConflict
		}
	}
	if err = s.validateReferenceHistory(ctx, tx, owner, d, create); err != nil {
		return Draft{}, err
	}
	if err = contents(ctx, tx, d); err != nil {
		return Draft{}, err
	}
	saved, err := read(ctx, tx, owner, d.ID)
	if err != nil {
		return Draft{}, err
	}
	return saved, tx.Commit(ctx)
}
