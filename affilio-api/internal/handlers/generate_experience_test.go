package handlers

import (
	"encoding/json"
	"testing"
)

func TestReusablePreviewRejectsAuthorExperience(t *testing.T) {
	t.Parallel()
	const link = "https://semrush.example/"
	tests := []struct {
		name            string
		text            string
		transition      string
		placementReason string
		want            bool
	}{
		{"neutral copy", "Semrush offers site audits.", "Audits show what to fix.", "Fits the section on audits.", true},
		{"blurb", "I have used Semrush for years.", "", "", false},
		{"transition", "Semrush offers site audits.", "I've used this tool for years.", "", false},
		{"placement reason", "Semrush offers site audits.", "", "Our tests support this section.", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raw, err := json.Marshal(storedReaderPreview{
				Language:        "en",
				HTML:            readerHTML("Semrush", link, tt.text),
				Text:            tt.text,
				Transition:      tt.transition,
				PlacementReason: tt.placementReason,
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, got := reusablePreview(string(raw), "en", "", "Semrush", link); got != tt.want {
				t.Fatalf("reusable = %v, want %v", got, tt.want)
			}
		})
	}
}
