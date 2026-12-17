package project

import (
	"context"
	"encoding/base64"
	"path/filepath"
	"strings"
)

type GenerationAnchor struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	ImageID     string `json:"imageId"`
	Description string `json:"description"`
}

type AnchorSelection struct {
	AnchorID   string `json:"anchorId"`
	Visibility string `json:"visibility"`
}

type AnchorSnapshot struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	ImageID     string `json:"imageId"`
	Description string `json:"description"`
	Visibility  string `json:"visibility"`
}

func (a AnchorSnapshot) anchor() GenerationAnchor {
	return GenerationAnchor{ID: a.ID, Kind: a.Kind, Name: a.Name, ImageID: a.ImageID, Description: a.Description}
}

func validGenerationAnchor(anchor GenerationAnchor) bool {
	return validID(anchor.ID) && validID(anchor.ImageID) && oneOf(anchor.Kind, "SCENE", "PROP") &&
		strings.TrimSpace(anchor.Name) != "" && fits(anchor.Name, 60) && fits(anchor.Description, 600)
}

func validAnchorSelections(selections []AnchorSelection, anchors map[string]GenerationAnchor) bool {
	if len(selections) > 3 {
		return false
	}
	seen := map[string]bool{}
	scenes := 0
	for _, selection := range selections {
		anchor, ok := anchors[selection.AnchorID]
		if !ok || seen[selection.AnchorID] || !oneOf(selection.Visibility, "VISIBLE", "OCCLUDED") {
			return false
		}
		seen[selection.AnchorID] = true
		if anchor.Kind == "SCENE" {
			scenes++
			if selection.Visibility != "VISIBLE" {
				return false
			}
		}
	}
	return scenes <= 1
}

func validAnchorSnapshots(snapshots []AnchorSnapshot) bool {
	anchors := map[string]GenerationAnchor{}
	selections := make([]AnchorSelection, 0, len(snapshots))
	for _, snapshot := range snapshots {
		if !validGenerationAnchor(snapshot.anchor()) {
			return false
		}
		anchors[snapshot.ID] = snapshot.anchor()
		selections = append(selections, AnchorSelection{AnchorID: snapshot.ID, Visibility: snapshot.Visibility})
	}
	return validAnchorSelections(selections, anchors)
}

func (s Store) anchorImagePath(owner, projectID, imageID string) string {
	return filepath.Join(s.ReferenceRoot, owner, projectID, "_anchors", imageID+".jpg")
}

// ResolveInputs uses one saved aggregate for character and environment inputs.
// Hidden props are kept in the returned snapshot but never become image inputs.
func (s Store) ResolveInputs(ctx context.Context, owner, projectID, panelID string, references []ReferenceSelection, selections []AnchorSelection) ([]string, []AnchorSnapshot, error) {
	if !s.hasReferences() || !validID(projectID) || !validID(panelID) || len(references) > 2 {
		return nil, nil, ErrReferenceMismatch
	}
	draft, err := s.Get(ctx, owner, projectID)
	if err != nil {
		return nil, nil, err
	}
	images, err := s.resolveCharacterReferences(ctx, draft, owner, projectID, panelID, references)
	if err != nil {
		return nil, nil, err
	}
	var panel *Panel
	for i := range draft.Panels {
		if draft.Panels[i].ID == panelID {
			panel = &draft.Panels[i]
			break
		}
	}
	if panel == nil || len(panel.AnchorReferences) != len(selections) {
		return nil, nil, ErrReferenceMismatch
	}
	for i, selection := range selections {
		if selection != panel.AnchorReferences[i] {
			return nil, nil, ErrReferenceMismatch
		}
	}
	anchors := map[string]GenerationAnchor{}
	for _, anchor := range draft.Anchors {
		anchors[anchor.ID] = anchor
	}
	if !validAnchorSelections(selections, anchors) {
		return nil, nil, ErrReferenceMismatch
	}
	blobs := s.blobStore()
	snapshots := make([]AnchorSnapshot, 0, len(selections))
	for _, selection := range selections {
		anchor := anchors[selection.AnchorID]
		snapshots = append(snapshots, AnchorSnapshot{ID: anchor.ID, Kind: anchor.Kind, Name: anchor.Name,
			ImageID: anchor.ImageID, Description: anchor.Description, Visibility: selection.Visibility})
		if selection.Visibility == "OCCLUDED" {
			continue
		}
		data, err := blobs.Get(ctx, anchorImageKey(owner, projectID, anchor.ImageID))
		if err != nil || len(data) > maxReferenceBytes {
			return nil, nil, ErrReferenceMismatch
		}
		images = append(images, "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(data))
	}
	if len(images) > 10 {
		return nil, nil, ErrReferenceMismatch
	}
	return images, snapshots, nil
}
