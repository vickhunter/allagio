package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCreateUserProgramRejectsBadBodies(t *testing.T) {
	// A rejected request must never need a database.
	router := gin.New()
	router.POST("/v1/user-programs", (&UserProgramsHandler{}).Create)

	for _, tc := range []struct {
		name, body, field string
	}{
		{"empty object", `{}`, "name"},
		{"malformed", `{"name":`, "body"},
		{"trailing JSON", `{"name":"Shop","domain":"shop.example"} {}`, "body"},
		{"wrong root type", `[]`, "body"},
		{"null", `null`, "body"},
		{"missing name", `{"domain":"shop.example"}`, "name"},
		{"blank name", `{"name":"   ","domain":"shop.example"}`, "name"},
		{"wrong name type", `{"name":123,"domain":"shop.example"}`, "name"},
		{"NUL in name", `{"name":"a\u0000b","domain":"shop.example"}`, "name"},
		{"long name", `{"name":"` + strings.Repeat("x", 256) + `","domain":"shop.example"}`, "name"},
		{"missing domain", `{"name":"Shop"}`, "domain"},
		{"wrong domain type", `{"name":"Shop","domain":42}`, "domain"},
		{"null domain", `{"name":"Shop","domain":null}`, "domain"},
		{"invalid domain", `{"name":"Shop","domain":"not a domain"}`, "domain"},
		{"unsupported scheme", `{"name":"Shop","domain":"ftp://shop.example"}`, "domain"},
		{"empty after normalization", `{"name":"Shop","domain":"https://"}`, "domain"},
		{"wrong link type", `{"name":"Shop","domain":"shop.example","affiliate_link":false}`, "affiliate_link"},
		{"mixed case link type", `{"name":"Shop","domain":"shop.example","Affiliate_Link":42}`, "affiliate_link"},
		{"null link", `{"name":"Shop","domain":"shop.example","affiliate_link":null}`, "affiliate_link"},
		{"invalid link", `{"name":"Shop","domain":"shop.example","affiliate_link":"javascript:alert(1)"}`, "affiliate_link"},
		{"repeated root dot", `{"name":"Shop","domain":"shop.example","affiliate_link":"https://shop.example../"}`, "affiliate_link"},
		{"long link", `{"name":"Shop","domain":"shop.example","affiliate_link":"https://shop.example/` + strings.Repeat("a", 512) + `"}`, "affiliate_link"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/user-programs", strings.NewReader(tc.body)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("got %d %s, want 400", rec.Code, rec.Body)
			}
			var problem struct {
				Error string `json:"error"`
				Field string `json:"field"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil || problem.Error == "" || problem.Field != tc.field {
				t.Fatalf("got %s, want a JSON error for %q", rec.Body, tc.field)
			}
		})
	}
}

func TestCreateUserProgramPersistsFields(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	siteID := createTestSite(t, db, "user-program-test", "publisher.example", "Publisher")
	handler := &UserProgramsHandler{DB: db}
	create := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		setSiteID(c, siteID)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/user-programs", strings.NewReader(body))
		handler.Create(c)
		return rec
	}
	first := create(`{"name":"Shop","domain":"https://www.Shop.example?ref=42"}`)
	if first.Code != http.StatusCreated {
		t.Fatalf("create without an optional link: %d %s", first.Code, first.Body)
	}
	duplicate := create(`{"name":"Shop","domain":"https://shop.example#products"}`)
	var problem map[string]string
	if duplicate.Code != http.StatusBadRequest || json.Unmarshal(duplicate.Body.Bytes(), &problem) != nil || problem["field"] != "domain" {
		t.Fatalf("duplicate domain: %d %s", duplicate.Code, duplicate.Body)
	}
	withLink := create(`{"Name":"Books","DOMAIN":"www.bücher.example.","AFFILIATE_LINK":"https://bücher.example./?ref=42"}`)
	if withLink.Code != http.StatusCreated {
		t.Fatalf("mixed case keys: %d %s", withLink.Code, withLink.Body)
	}
	programs, err := db.ListUserPrograms(context.Background(), siteID)
	if err != nil {
		t.Fatal(err)
	}
	if len(programs) != 2 || programs[1].Domain != "shop.example" {
		t.Fatalf("unexpected saved programs: %+v", programs)
	}
	books := programs[0]
	if books.Name != "Books" || books.Domain != "xn--bcher-kva.example" || books.Link != "https://bücher.example./?ref=42" {
		t.Fatalf("unexpected saved internationalized program: %+v", books)
	}
}
