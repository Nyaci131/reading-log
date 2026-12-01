package book

import (
	"errors"
	"testing"
)

func TestValidateCreate_SuccessAndDefaults(t *testing.T) {
	got, err := ValidateCreate(CreateInput{
		Title:      "  The Pragmatic Programmer  ",
		Author:     "  Andrew Hunt  ",
		TotalPages: 352,
		Note:       "  classic  ",
		CoverURL:   "  /covers/craft.svg  ",
		Rating:     5,
		Genre:      "  Разработка  ",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Title != "The Pragmatic Programmer" {
		t.Errorf("got title %q", got.Title)
	}
	if got.Author != "Andrew Hunt" {
		t.Errorf("got author %q", got.Author)
	}
	if got.Status != StatusPlanned {
		t.Errorf("expected default status %q, got %q", StatusPlanned, got.Status)
	}
	if got.Note != "classic" || got.CoverURL != "/covers/craft.svg" || got.Rating != 5 || got.Genre != "Разработка" {
		t.Errorf("unexpected normalized fields: %+v", got)
	}
}

func TestValidateCreate_Errors(t *testing.T) {
	cases := []struct {
		name string
		in   CreateInput
	}{
		{
			name: "empty title",
			in:   CreateInput{Title: "   ", Author: "Author", TotalPages: 100},
		},
		{
			name: "empty author",
			in:   CreateInput{Title: "Title", Author: "", TotalPages: 100},
		},
		{
			name: "zero total pages",
			in:   CreateInput{Title: "Title", Author: "Author", TotalPages: 0},
		},
		{
			name: "negative current page",
			in:   CreateInput{Title: "Title", Author: "Author", TotalPages: 100, CurrentPage: -1},
		},
		{
			name: "current page exceeds total pages",
			in:   CreateInput{Title: "Title", Author: "Author", TotalPages: 100, CurrentPage: 101},
		},
		{
			name: "invalid status",
			in:   CreateInput{Title: "Title", Author: "Author", TotalPages: 100, Status: Status("archived")},
		},
		{
			name: "unsafe cover_url scheme",
			in:   CreateInput{Title: "Title", Author: "Author", TotalPages: 100, CoverURL: "javascript:alert(1)"},
		},
		{
			name: "path traversal cover_url",
			in:   CreateInput{Title: "Title", Author: "Author", TotalPages: 100, CoverURL: "/covers/../secret"},
		},
		{
			name: "rating out of range",
			in:   CreateInput{Title: "Title", Author: "Author", TotalPages: 100, Rating: 6},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ValidateCreate(tc.in)
			var valErr *ValidationError
			if !errors.As(err, &valErr) {
				t.Fatalf("expected ValidationError, got %v", err)
			}
		})
	}
}

func TestApplyUpdateAndStats(t *testing.T) {
	existing := Book{
		ID:          1,
		Title:       "Dune",
		Author:      "Frank Herbert",
		TotalPages:  688,
		CurrentPage: 50,
		Status:      StatusReading,
	}

	newPage := 200
	newStatus := StatusReading
	newNote := "Great world-building"
	newCover := "https://example.com/dune.jpg"
	newRating := 5
	newGenre := "Фантастика"
	updated, err := ApplyUpdate(existing, UpdateInput{
		CurrentPage: &newPage,
		Status:      &newStatus,
		Note:        &newNote,
		CoverURL:    &newCover,
		Rating:      &newRating,
		Genre:       &newGenre,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updated.CurrentPage != 200 || updated.CoverURL != newCover || updated.Rating != 5 || updated.Genre != newGenre {
		t.Fatalf("unexpected updated book: %+v", updated)
	}

	tooManyPages := 700
	_, err = ApplyUpdate(existing, UpdateInput{CurrentPage: &tooManyPages})
	var valErr *ValidationError
	if !errors.As(err, &valErr) {
		t.Fatalf("expected ValidationError when current_page > total_pages, got %v", err)
	}

	stats := ComputeStats([]Book{
		updated,
		{Status: StatusFinished, CurrentPage: 100, Rating: 3},
		{Status: StatusPlanned, CurrentPage: 0, Rating: 0},
	})
	if stats.TotalBooks != 3 || stats.PagesRead != 300 || stats.RatedBooks != 2 || stats.AverageRating != "4.0" {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}
