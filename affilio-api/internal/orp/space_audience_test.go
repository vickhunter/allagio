package orp

import "testing"

func TestSpaceAudienceIsARange(t *testing.T) {
	tests := []struct {
		name     string
		audience string
		wantPath string
	}{
		{"range", `{"size":"1k-10k","regions":[{"code":"IT","share":">50%"}],"k_min":50,"source":"self_report"}`, ""},
		{"exact number", `{"size":4200}`, "/body/space/audience/size"},
		{"exact number as text", `{"size":"4200"}`, "/body/space/audience/size"},
		{"finer range", `{"size":"1k-5k"}`, "/body/space/audience/size"},
		{"another field", `{"subscribers":4200}`, "/body/space/audience/subscribers"},
		{"exact share", `{"regions":[{"code":"IT","share":"62%"}]}`, "/body/space/audience/regions"},
		{"extra region field", `{"regions":[{"code":"IT","share":">50%","people":4200}]}`, "/body/space/audience/regions"},
		{"small groups", `{"k_min":10}`, "/body/space/audience/k_min"},
		{"unknown source", `{"source":"guess"}`, "/body/space/audience/source"},
		{"not an object", `4200`, "/body/space/audience"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decoded, _, ok := DecodeJSON([]byte(tt.audience))
			if !ok {
				t.Fatalf("invalid JSON %s", tt.audience)
			}
			problem, bad := checkSpaceBody(map[string]any{
				"action": "put",
				"space": map[string]any{
					"id": "sp_news_1", "kind": "newsletter.issue", "platform": "newsletter",
					"title": "Indie Stack Weekly", "audience": decoded,
				},
			})
			if bad != (tt.wantPath != "") {
				t.Fatalf("bad %v, want path %q", bad, tt.wantPath)
			}
			if problem.Field != tt.wantPath {
				t.Fatalf("field %q, want %q", problem.Field, tt.wantPath)
			}
		})
	}
}
