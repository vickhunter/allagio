package services

import (
	"strings"
	"testing"
)

func TestClaimsAuthorExperience(t *testing.T) {
	t.Parallel()
	tests := []struct {
		text string
		want bool
	}{
		{"I've used Semrush for years.", true},
		{"We tested it on ten sites.", true},
		{"We personally recommend this tool.", true},
		{"In my experience, it is fast.", true},
		{"It works really well for me.", true},
		{"L'ho provato per un mese.", true},
		{"Abbiamo testato il prodotto.", true},
		{"Consigliamo questo strumento.", true},
		{"Consigliamo Semrush a tutti.", true},
		{"Lo uso ogni giorno.", true},
		{"Nella mia esperienza è veloce.", true},
		{"Mi trovo molto bene.", true},
		{"Semrush offers keyword research and site audits.", false},
		{"Teams that use Semrush can export reports.", false},
		{"Your own tests will show if it fits.", false},
		{"Il consiglio è confrontare i piani.", false},
		{"Semrush include la ricerca delle parole chiave.", false},
		{"Chi ha provato altri strumenti può importare i dati.", false},
		{"La scelta dipende dal tuo uso.", false},
		{"Semrush automatizza i test A/B.", false},
		{"Aumenta i like sui social.", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			t.Parallel()
			if got := ClaimsAuthorExperience(tt.text); got != tt.want {
				t.Fatalf("ClaimsAuthorExperience(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

func TestSanitizeReaderCopyRejectsAuthorExperience(t *testing.T) {
	t.Parallel()
	if _, ok := SanitizeReaderCopy("I have used Semrush for years.", ""); ok {
		t.Fatal("copy that invents an experience was accepted")
	}
	if _, ok := SanitizeReaderCopy("Semrush offers site audits.", ""); !ok {
		t.Fatal("neutral copy was rejected")
	}
}

func TestBuildGenPromptForbidsAuthorVoice(t *testing.T) {
	t.Parallel()
	prompt := buildGenPrompt(ContentRequest{ProgramName: "Semrush"})
	if strings.Contains(prompt, "original article author") {
		t.Fatalf("prompt still asks for the author's voice: %s", prompt)
	}
	if !strings.Contains(prompt, "Never write in the first person") {
		t.Fatalf("prompt does not forbid the first person: %s", prompt)
	}
}
