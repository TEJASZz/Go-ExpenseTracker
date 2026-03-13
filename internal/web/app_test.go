package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"expense-tracker/internal/config"
	"expense-tracker/internal/store"
)

func newTestApp(t *testing.T) (*App, *store.Store) {
	t.Helper()

	s, err := store.Open(filepath.Join(t.TempDir(), "expense-tracker.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	t.Cleanup(func() {
		_ = s.Close()
	})

	app, err := New(config.Config{
		Port:        "8080",
		DBPath:      "test.db",
		AppCurrency: "USD",
		AppEnv:      "test",
	}, slog.New(slog.NewTextHandler(io.Discard, nil)), s)
	if err != nil {
		t.Fatalf("new app: %v", err)
	}

	return app, s
}

func TestDashboardPage(t *testing.T) {
	app, _ := newTestApp(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	app.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	body := rec.Body.String()
	if !strings.Contains(body, "Dashboard") {
		t.Fatalf("expected dashboard content, got %q", body)
	}

	if !strings.Contains(body, `class="brand"`) {
		t.Fatalf("expected branded sidebar header, got %q", body)
	}

	if !strings.Contains(body, `rel="icon" href="/static/logo.svg"`) {
		t.Fatalf("expected favicon link in head, got %q", body)
	}
}

func TestStaticLogoServed(t *testing.T) {
	app, _ := newTestApp(t)

	req := httptest.NewRequest(http.MethodGet, "/static/logo.svg", nil)
	rec := httptest.NewRecorder()

	app.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	if !strings.Contains(rec.Header().Get("Content-Type"), "image/svg+xml") {
		t.Fatalf("expected svg content type, got %q", rec.Header().Get("Content-Type"))
	}

	if !strings.Contains(rec.Body.String(), "<svg") {
		t.Fatalf("expected svg body, got %q", rec.Body.String())
	}
}

func TestCreateCategoryValidationRerendersForm(t *testing.T) {
	app, _ := newTestApp(t)

	form := url.Values{}
	form.Set("name", "")
	form.Set("kind", "expense")

	req := httptest.NewRequest(http.MethodPost, "/categories", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	app.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", rec.Code)
	}

	if !strings.Contains(rec.Body.String(), "Category name is required") {
		t.Fatalf("expected validation error in response, got %q", rec.Body.String())
	}
}

func TestCreateCategoryRedirectsOnSuccess(t *testing.T) {
	app, s := newTestApp(t)

	form := url.Values{}
	form.Set("name", "Books")
	form.Set("kind", "expense")

	req := httptest.NewRequest(http.MethodPost, "/categories", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	app.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", rec.Code)
	}

	categories, err := s.ListCategories("expense")
	if err != nil {
		t.Fatalf("list categories: %v", err)
	}

	found := false
	for _, category := range categories {
		if category.Name == "Books" {
			found = true
			break
		}
	}

	if !found {
		t.Fatal("expected Books category to be persisted")
	}
}

func TestCreateEntryValidationRerendersForm(t *testing.T) {
	app, s := newTestApp(t)

	categories, err := s.ListCategories("expense")
	if err != nil {
		t.Fatalf("list categories: %v", err)
	}
	if len(categories) == 0 {
		t.Fatal("expected seeded expense categories")
	}

	form := url.Values{}
	form.Set("kind", "expense")
	form.Set("title", "")
	form.Set("amount", "12.50")
	form.Set("category_id", strconv.FormatInt(categories[0].ID, 10))
	form.Set("entry_date", "2026-03-11")

	req := httptest.NewRequest(http.MethodPost, "/entries", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	app.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", rec.Code)
	}

	if !strings.Contains(rec.Body.String(), "Entry title is required") {
		t.Fatalf("expected validation error in response, got %q", rec.Body.String())
	}
}

func TestCreateEntryRedirectsOnSuccess(t *testing.T) {
	app, s := newTestApp(t)

	categories, err := s.ListCategories("expense")
	if err != nil {
		t.Fatalf("list categories: %v", err)
	}
	if len(categories) == 0 {
		t.Fatal("expected seeded expense categories")
	}

	form := url.Values{}
	form.Set("kind", "expense")
	form.Set("title", "Lunch")
	form.Set("amount", "12.50")
	form.Set("category_id", strconv.FormatInt(categories[0].ID, 10))
	form.Set("entry_date", "2026-03-11")
	form.Set("notes", "Team lunch")

	req := httptest.NewRequest(http.MethodPost, "/entries", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	app.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", rec.Code)
	}

	entries, err := s.ListEntries(store.EntryFilter{Month: "2026-03"})
	if err != nil {
		t.Fatalf("list entries: %v", err)
	}

	if len(entries) != 1 || entries[0].Title != "Lunch" {
		t.Fatalf("expected Lunch entry to be persisted, got %+v", entries)
	}
}

func TestMissingEntryEditReturnsNotFound(t *testing.T) {
	app, _ := newTestApp(t)

	req := httptest.NewRequest(http.MethodGet, "/entries/999/edit", nil)
	rec := httptest.NewRecorder()

	app.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestNormalizedMonthFallsBackForInvalidInput(t *testing.T) {
	got := normalizedMonth("2026-13")
	if got == "2026-13" {
		t.Fatalf("expected invalid month to fall back, got %q", got)
	}
}
