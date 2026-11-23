// Package project implements the T03 eight-panel aggregate, not the future generation API.
package project

import (
	"errors"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/google/uuid"
)

type Details struct {
	Age        string `json:"age"`
	Gender     string `json:"gender"`
	Occupation string `json:"occupation"`
	Summary    string `json:"summary"`
	Backstory  string `json:"backstory"`
	Notes      string `json:"notes"`
}
type Character struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	Appearance      string             `json:"appearance"`
	Costume         string             `json:"costume"`
	Traits          string             `json:"traits"`
	Details         *Details           `json:"details,omitempty"`
	Versions        []CharacterVersion `json:"versions,omitempty"`
	ActiveVersionID string             `json:"activeVersionId,omitempty"`
}
type Dialogue struct {
	ID        string  `json:"id"`
	SpeakerID *string `json:"speakerId"`
	Kind      string  `json:"kind"`
	Text      string  `json:"text"`
}
type PanelOutfit struct {
	CharacterID string `json:"characterId"`
	Costume     string `json:"costume"`
}

const NoSampleSketch = -1

type Panel struct {
	ID               string            `json:"id"`
	Narrative        string            `json:"narrative"`
	Scene            string            `json:"scene"`
	Shot             string            `json:"shot"`
	Angle            string            `json:"angle"`
	Action           string            `json:"action"`
	Emotion          string            `json:"emotion"`
	CharacterIDs     []string          `json:"characterIds"`
	Continuity       string            `json:"continuity"`
	Dialogues          []Dialogue        `json:"dialogues"`
	LetteringPlacement *string           `json:"letteringPlacement,omitempty"`
	GeneratedImage     *GeneratedImage   `json:"generatedImage,omitempty"`
	PreviousImage      *GeneratedImage   `json:"previousImage,omitempty"`
	Outfits            []PanelOutfit     `json:"outfits,omitempty"`
	ReferenceView      string            `json:"referenceView,omitempty"`
	AnchorReferences   []AnchorSelection `json:"anchorReferences,omitempty"`
	SketchIndex        int               `json:"sketchIndex"`
}
type GeneratedImage struct {
	ID         string               `json:"id"`
	Source     string               `json:"source"`
	References []ReferenceSelection `json:"references,omitempty"`
	Anchors    []AnchorSnapshot     `json:"anchors,omitempty"`
}
type Draft struct {
	SchemaVersion int                `json:"schemaVersion"`
	ID            string             `json:"id"`
	Title         string             `json:"title"`
	StoryBrief    string             `json:"storyBrief"`
	Version       int64              `json:"version"`
	UpdatedAt     string             `json:"updatedAt"`
	SamplePreset  string             `json:"samplePreset,omitempty"`
	StylePreset   string             `json:"stylePreset"`
	Format        string             `json:"format"`
	Direction     string             `json:"direction"`
	Characters    []Character        `json:"characters"`
	Panels        []Panel            `json:"panels"`
	Anchors       []GenerationAnchor `json:"anchors,omitempty"`
}

func validID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}

// Match JavaScript's string length so both boundaries agree for emoji as well as CJK.
func fits(s string, limit int) bool {
	return len(utf16.Encode([]rune(s))) <= limit && !strings.ContainsRune(s, 0)
}
func oneOf(s string, values ...string) bool {
	for _, v := range values {
		if s == v {
			return true
		}
	}
	return false
}
func (d Draft) Validate() error {
	invalid := errors.New("漫画数据不完整或超出支持范围，请检查角色、分镜和对白。")
	if d.SchemaVersion != 1 || d.Version < 1 || d.Version > 9007199254740990 || !validID(d.ID) || !fits(d.Title, 80) || strings.TrimSpace(d.Title) == "" || !fits(d.StoryBrief, 1200) {
		return invalid
	}
	if _, err := time.Parse(time.RFC3339Nano, d.UpdatedAt); err != nil {
		return invalid
	}
	if !oneOf(d.SamplePreset, "", "campus-club", "campus-club-3d") || !oneOf(d.StylePreset, "CN_COLOR_CLEARLINE", "KR_COLOR_WEBTOON", "JP_MONO_TONE", "ANIME_3D") || !oneOf(d.Format, "VERTICAL_STRIP", "PAGED") {
		return invalid
	}
	if (d.Format == "VERTICAL_STRIP" && d.Direction != "TOP_TO_BOTTOM") || (d.Format == "PAGED" && !oneOf(d.Direction, "LEFT_TO_RIGHT", "RIGHT_TO_LEFT")) {
		return invalid
	}
	if len(d.Characters) != 2 || len(d.Panels) != 8 {
		return invalid
	}
	ids := map[string]bool{d.ID: true}
	cast := map[string]bool{}
	add := func(id string) bool {
		if !validID(id) || ids[id] {
			return false
		}
		ids[id] = true
		return true
	}
	versionsByCharacter := map[string]map[string]bool{}
	for _, c := range d.Characters {
		if !add(c.ID) || !fits(c.Name, 40) || !fits(c.Appearance, 500) || !fits(c.Costume, 300) || !fits(c.Traits, 300) {
			return invalid
		}
		cast[c.ID] = true
		versions := map[string]bool{}
		if len(c.Versions) > 12 {
			return invalid
		}
		for _, v := range c.Versions {
			if !add(v.ID) || !validID(v.ImageID) || (v.TurnaroundImageID != "" && !validID(v.TurnaroundImageID)) || !fits(v.Name, 40) || !fits(v.Appearance, 500) || !fits(v.Costume, 300) || !fits(v.Traits, 300) {
				return invalid
			}
			versions[v.ID] = true
			views := []string{v.FrontImageID, v.LeftImageID, v.BackImageID, v.RightImageID}
			hasViews := false
			for _, id := range views {
				hasViews = hasViews || id != ""
			}
			if hasViews {
				for _, id := range views {
					if !validID(id) {
						return invalid
					}
				}
			}
		}
		if c.ActiveVersionID != "" && !versions[c.ActiveVersionID] {
			return invalid
		}
		versionsByCharacter[c.ID] = versions
		if x := c.Details; x != nil && (!fits(x.Age, 20) || !fits(x.Gender, 20) || !fits(x.Occupation, 80) || !fits(x.Summary, 120) || !fits(x.Backstory, 1200) || !fits(x.Notes, 1200)) {
			return invalid
		}
	}
	anchors := map[string]GenerationAnchor{}
	if len(d.Anchors) > 12 {
		return invalid
	}
	for _, anchor := range d.Anchors {
		if !validGenerationAnchor(anchor) || !add(anchor.ID) {
			return invalid
		}
		anchors[anchor.ID] = anchor
	}
	for _, p := range d.Panels {
		if !validAnchorSelections(p.AnchorReferences, anchors) {
			return invalid
		}
		if p.PreviousImage != nil && (p.GeneratedImage == nil || p.PreviousImage.ID == p.GeneratedImage.ID) {
			return invalid
		}
		for _, asset := range []*GeneratedImage{p.GeneratedImage, p.PreviousImage} {
			if asset == nil {
				continue
			}
			if !validAnchorSnapshots(asset.Anchors) {
				return invalid
			}
			if !validID(asset.ID) || !oneOf(asset.Source, "mock", "ark", "upload") || len(asset.References) > 2 {
				return invalid
			}
			seen := map[string]bool{}
			for _, ref := range asset.References {
				if seen[ref.CharacterID] || !versionsByCharacter[ref.CharacterID][ref.VersionID] || !oneOf(ref.View, "", "FRONT", "LEFT", "BACK", "RIGHT") || (ref.SingleView && ref.View == "") {
					return invalid
				}
				seen[ref.CharacterID] = true
			}
		}
		if !oneOf(p.ReferenceView, "", "FRONT", "LEFT", "BACK", "RIGHT") || (p.LetteringPlacement != nil && !oneOf(*p.LetteringPlacement, "BELOW", "ABOVE", "OVERLAY_TOP", "OVERLAY_BOTTOM")) || !add(p.ID) || p.SketchIndex < NoSampleSketch || p.SketchIndex >= 8 || len(p.CharacterIDs) == 0 || len(p.CharacterIDs) > 2 || p.Dialogues == nil || len(p.Dialogues) > 8 || !oneOf(p.Shot, "ESTABLISHING", "WIDE", "MEDIUM", "CLOSE_UP", "EXTREME_CLOSE_UP") {
			return invalid
		}
		for _, s := range []string{p.Narrative, p.Scene, p.Angle, p.Action, p.Emotion, p.Continuity} {
			if !fits(s, 1000) {
				return invalid
			}
		}
		if len(p.Outfits) > len(d.Characters) {
			return invalid
		}
		outfits := map[string]bool{}
		for _, outfit := range p.Outfits {
			if outfits[outfit.CharacterID] || !cast[outfit.CharacterID] || !fits(outfit.Costume, 300) {
				return invalid
			}
			outfits[outfit.CharacterID] = true
		}
		panelCast := map[string]bool{}
		for _, id := range p.CharacterIDs {
			if !cast[id] || panelCast[id] {
				return invalid
			}
			panelCast[id] = true
		}
		for _, line := range p.Dialogues {
			if !add(line.ID) || !oneOf(line.Kind, "NARRATION", "SPEECH", "SFX") || !fits(line.Text, 500) || (line.SpeakerID != nil && !panelCast[*line.SpeakerID]) {
				return invalid
			}
		}
	}
	return nil
}
