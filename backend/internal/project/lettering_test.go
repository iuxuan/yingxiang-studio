package project

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"
)

func TestLetteringLayout(t *testing.T) {
	d := fixture(t)
	data, err := os.ReadFile("testdata/lettering.json")
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err = json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err = json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	panel := body["panels"].([]any)[0].(map[string]any)
	line := panel["dialogues"].([]any)[0].(map[string]any)
	body["pageTemplates"] = fields["pageTemplates"]
	panel["crop"] = fields["crop"]
	panel["letteringPlacement"] = fields["letteringPlacement"]
	line["balloon"] = fields["balloon"]
	check := func(want bool) Draft {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		got, err := decodeDraft(data)
		if err == nil {
			err = got.Validate()
		}
		if (err == nil) != want {
			t.Fatalf("want valid=%v, got %v", want, err)
		}
		return got
	}
	got := check(true)
	got.Panels[0].Dialogues[0].Balloon.X = math.NaN()
	if got.Validate() == nil {
		t.Fatal("accepted NaN")
	}
	for _, bad := range []any{nil, map[string]any{"x": 0, "y": 0, "tailX": 0}, map[string]any{"x": 1.51, "y": 0}, map[string]any{"x": 0}, map[string]any{"x": 0, "y": 0, "shape": "BAD"}} {
		line["balloon"] = bad
		check(false)
	}
	line["balloon"] = fields["balloon"]
	panel["crop"].(map[string]any)["zoom"] = 4.1
	check(false)
	delete(panel, "crop")
	for _, ids := range [][]string{{}, {"ONE_FULL"}, {"FIVE_ACTION", "FOUR_TALL"}, {"FOUR_TALL", "FOUR_TALL", "BAD"}} {
		body["pageTemplates"] = ids
		check(false)
	}
}

func TestCampusLayouts(t *testing.T) {
	data, err := os.ReadFile("testdata/campus-layout.json")
	if err != nil {
		t.Fatal(err)
	}
	var samples []json.RawMessage
	if err := json.Unmarshal(data, &samples); err != nil || len(samples) != 2 {
		t.Fatalf("expected two samples, got %d (%v)", len(samples), err)
	}
	for _, raw := range samples {
		draft, err := decodeDraft(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := draft.Validate(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCampusLayoutPersists(t *testing.T) {
	pool := poolForTest(t)
	data, err := os.ReadFile("testdata/campus-layout.json")
	if err != nil {
		t.Fatal(err)
	}
	var drafts []Draft
	if err = json.Unmarshal(data, &drafts); err != nil {
		t.Fatal(err)
	}
	r := router(t, pool)
	a := register(t, r, "layout_user")
	for _, want := range drafts {
		created := call(r, a, "POST", "/api/projects", want)
		if created.Code != 200 && created.Code != 201 {
			t.Fatalf("create: %d %s", created.Code, created.Body.String())
		}
		got := readDraft(t, call(r, a, "GET", "/api/projects/"+want.ID, nil))
		if !reflect.DeepEqual(got.PageTemplates, want.PageTemplates) {
			t.Fatalf("templates changed: %v", got.PageTemplates)
		}
		before, _ := json.Marshal(want.Panels)
		after, _ := json.Marshal(got.Panels)
		if string(after) != string(before) {
			t.Fatalf("panels changed after save and reopen\nbefore %s\nafter  %s", before, after)
		}
	}
}
