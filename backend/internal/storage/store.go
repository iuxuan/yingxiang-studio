// Package storage provides a unified blob storage abstraction backed by either
// an S3-compatible object store (e.g. Cloudflare R2) or the local filesystem.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	NamespaceReferences  = "character-references"
	NamespacePanelImages = "panel-images"
)

// BlobStore persists and retrieves private user image assets by slash-delimited object key.
// Missing keys must return an error matching errors.Is(err, os.ErrNotExist).
type BlobStore interface {
	Backend() string
	Put(ctx context.Context, key, contentType string, data []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
	Exists(ctx context.Context, key string) (bool, error)
	Delete(ctx context.Context, key string) (bool, error)
	DeletePrefix(ctx context.Context, prefix string) (int, error)
	CheckReady(ctx context.Context) error
}

func cleanKey(raw string) (string, error) {
	if raw == "" || strings.HasPrefix(raw, "/") || strings.Contains(raw, "\\") || strings.ContainsRune(raw, 0) {
		return "", fmt.Errorf("invalid asset key %q", raw)
	}
	cleaned := path.Clean(raw)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || cleaned != strings.TrimSuffix(raw, "/") {
		return "", fmt.Errorf("invalid asset key %q", raw)
	}
	return cleaned, nil
}

// LocalStore stores assets on the local filesystem, mapping character-references/* and panel-images/*
// to their respective root directories for backwards compatibility with local dev and tests.
type LocalStore struct {
	ReferenceRoot  string
	PanelImageRoot string
}

func NewLocalStore(referenceRoot, panelImageRoot string) *LocalStore {
	return &LocalStore{
		ReferenceRoot:  referenceRoot,
		PanelImageRoot: panelImageRoot,
	}
}

func (l *LocalStore) Backend() string { return "local" }

func (l *LocalStore) resolvePath(rawKey string, allowDirPrefix bool) (string, error) {
	trimmed := strings.TrimSuffix(rawKey, "/")
	key, err := cleanKey(trimmed)
	if err != nil {
		return "", err
	}
	switch {
	case key == NamespaceReferences && allowDirPrefix:
		if l.ReferenceRoot == "" {
			return "", os.ErrNotExist
		}
		return l.ReferenceRoot, nil
	case strings.HasPrefix(key, NamespaceReferences+"/"):
		if l.ReferenceRoot == "" {
			return "", os.ErrNotExist
		}
		rel := strings.TrimPrefix(key, NamespaceReferences+"/")
		return filepath.Join(l.ReferenceRoot, filepath.FromSlash(rel)), nil
	case key == NamespacePanelImages && allowDirPrefix:
		if l.PanelImageRoot == "" {
			return "", os.ErrNotExist
		}
		return l.PanelImageRoot, nil
	case strings.HasPrefix(key, NamespacePanelImages+"/"):
		if l.PanelImageRoot == "" {
			return "", os.ErrNotExist
		}
		rel := strings.TrimPrefix(key, NamespacePanelImages+"/")
		return filepath.Join(l.PanelImageRoot, filepath.FromSlash(rel)), nil
	default:
		return "", fmt.Errorf("unsupported asset namespace in key %q", rawKey)
	}
}

func (l *LocalStore) Put(_ context.Context, key, _ string, data []byte) error {
	target, err := l.resolvePath(key, false)
	if err != nil {
		return err
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".asset-*.tmp")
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

func (l *LocalStore) Get(_ context.Context, key string) ([]byte, error) {
	target, err := l.resolvePath(key, false)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(target)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(target)
}

func (l *LocalStore) Exists(_ context.Context, key string) (bool, error) {
	target, err := l.resolvePath(key, false)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	info, err := os.Stat(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return info.Mode().IsRegular(), nil
}

func (l *LocalStore) Delete(_ context.Context, key string) (bool, error) {
	target, err := l.resolvePath(key, false)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if err := os.Remove(target); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (l *LocalStore) DeletePrefix(_ context.Context, prefix string) (int, error) {
	dir, err := l.resolvePath(prefix, true)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	if _, err := os.Stat(dir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	removed := 0
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, walkErr error) error {
		if walkErr == nil && !d.IsDir() {
			removed++
		}
		return nil
	})
	if err := os.RemoveAll(dir); err != nil {
		return 0, err
	}
	return removed, nil
}

func (l *LocalStore) CheckReady(_ context.Context) error {
	for _, dir := range []string{l.ReferenceRoot, l.PanelImageRoot} {
		if dir == "" {
			continue
		}
		if err := ensureWritableDir(dir); err != nil {
			return err
		}
	}
	return nil
}

func ensureWritableDir(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	probe, err := os.CreateTemp(dir, ".readyz-*")
	if err != nil {
		return err
	}
	name := probe.Name()
	_ = probe.Close()
	return os.Remove(name)
}
