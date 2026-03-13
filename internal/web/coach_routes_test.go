package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"expense-tracker/internal/domain"
)

func TestNavigationIncludesCoachPages(t *testing.T) {
	app, _ := newTestApp(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	app.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	body := rec.Body.String()
	for _, label := range []string{"Review", "Insights", "Settings"} {
		if !strings.Contains(body, label) {
			t.Fatalf("expected navigation to include %q, got %q", label, body)
		}
	}
}

func TestDashboardShowsCoachTask(t *testing.T) {
	app, s := newTestApp(t)

	categoryID, err := s.CreateCategory(domain.Category{Name: "Dashboard Coach", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	if _, err := s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindExpense,
		Title:       "Snacks",
		AmountMinor: 650,
		CategoryID:  categoryID,
		EntryDate:   "2026-03-08",
	}); err != nil {
		t.Fatalf("create entry: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/?month=2026-03", nil)
	rec := httptest.NewRecorder()

	app.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	if !strings.Contains(rec.Body.String(), "Open review queue") {
		t.Fatalf("expected dashboard coach CTA, got %q", rec.Body.String())
	}
}

func TestReviewPageShowsUnreviewedEntry(t *testing.T) {
	app, s := newTestApp(t)

	categoryID, err := s.CreateCategory(domain.Category{Name: "Review Page", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	if _, err := s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindExpense,
		Title:       "Coffee Beans",
		AmountMinor: 1250,
		CategoryID:  categoryID,
		EntryDate:   "2026-03-09",
	}); err != nil {
		t.Fatalf("create entry: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/review?month=2026-03", nil)
	rec := httptest.NewRecorder()

	app.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	body := rec.Body.String()
	if !strings.Contains(body, "Coffee Beans") || !strings.Contains(body, "Mark reviewed") {
		t.Fatalf("expected review queue content, got %q", body)
	}
}

func TestReviewEntryRedirectsAndClearsQueue(t *testing.T) {
	app, s := newTestApp(t)

	categoryID, err := s.CreateCategory(domain.Category{Name: "Review Action", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	entryID, err := s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindExpense,
		Title:       "Tea",
		AmountMinor: 500,
		CategoryID:  categoryID,
		EntryDate:   "2026-03-05",
	})
	if err != nil {
		t.Fatalf("create entry: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/entries/"+strconv.FormatInt(entryID, 10)+"/review?month=2026-03", nil)
	rec := httptest.NewRecorder()

	app.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", rec.Code)
	}

	queue, err := s.ListUnreviewedEntries("2026-03")
	if err != nil {
		t.Fatalf("list unreviewed entries: %v", err)
	}
	if len(queue) != 0 {
		t.Fatalf("expected empty review queue, got %+v", queue)
	}
}

func TestSettingsPageAndSave(t *testing.T) {
	app, s := newTestApp(t)

	getReq := httptest.NewRequest(http.MethodGet, "/settings", nil)
	getRec := httptest.NewRecorder()
	app.Routes().ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", getRec.Code)
	}
	if !strings.Contains(getRec.Body.String(), "Review day") {
		t.Fatalf("expected settings form, got %q", getRec.Body.String())
	}

	form := url.Values{}
	form.Set("review_day", "Friday")
	form.Set("tone", "direct")
	form.Set("celebrations_enabled", "0")

	postReq := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader(form.Encode()))
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postRec := httptest.NewRecorder()
	app.Routes().ServeHTTP(postRec, postReq)

	if postRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", postRec.Code)
	}

	prefs, err := s.GetCoachPreferences()
	if err != nil {
		t.Fatalf("get coach preferences: %v", err)
	}
	if prefs.ReviewDay != "Friday" || prefs.Tone != "direct" || prefs.CelebrationsEnabled {
		t.Fatalf("unexpected saved preferences: %+v", prefs)
	}
}

func TestSettingsSaveTreatsCheckedCelebrationsAsEnabled(t *testing.T) {
	app, s := newTestApp(t)

	form := url.Values{}
	form.Add("review_day", "Monday")
	form.Add("tone", "calm")
	form.Add("celebrations_enabled", "0")
	form.Add("celebrations_enabled", "1")

	req := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	app.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", rec.Code)
	}

	prefs, err := s.GetCoachPreferences()
	if err != nil {
		t.Fatalf("get coach preferences: %v", err)
	}
	if !prefs.CelebrationsEnabled {
		t.Fatalf("expected celebrations to stay enabled, got %+v", prefs)
	}
}

func TestFeedbackPageAndCreate(t *testing.T) {
	app, s := newTestApp(t)

	getReq := httptest.NewRequest(http.MethodGet, "/feedback", nil)
	getRec := httptest.NewRecorder()
	app.Routes().ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", getRec.Code)
	}
	if !strings.Contains(getRec.Body.String(), "Feedback log") {
		t.Fatalf("expected feedback page, got %q", getRec.Body.String())
	}

	form := url.Values{}
	form.Set("kind", "idea")
	form.Set("content", "Show the strongest spending week on the dashboard.")

	postReq := httptest.NewRequest(http.MethodPost, "/feedback", strings.NewReader(form.Encode()))
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postRec := httptest.NewRecorder()
	app.Routes().ServeHTTP(postRec, postReq)

	if postRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", postRec.Code)
	}

	items, err := s.ListFeedbackItems(10)
	if err != nil {
		t.Fatalf("list feedback items: %v", err)
	}
	if len(items) != 1 || items[0].Kind != "idea" {
		t.Fatalf("expected persisted feedback item, got %+v", items)
	}
}

func TestInsightsPageShowsNarrative(t *testing.T) {
	app, s := newTestApp(t)

	incomeID, err := s.CreateCategory(domain.Category{Name: "Insight Salary", Kind: domain.EntryKindIncome})
	if err != nil {
		t.Fatalf("create income category: %v", err)
	}
	expenseID, err := s.CreateCategory(domain.Category{Name: "Insight Food", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create expense category: %v", err)
	}

	entries := []domain.Entry{
		{Kind: domain.EntryKindIncome, Title: "Salary", AmountMinor: 250000, CategoryID: incomeID, EntryDate: "2026-03-01"},
		{Kind: domain.EntryKindExpense, Title: "Food Feb", AmountMinor: 7000, CategoryID: expenseID, EntryDate: "2026-02-02"},
		{Kind: domain.EntryKindExpense, Title: "Food Mar", AmountMinor: 9000, CategoryID: expenseID, EntryDate: "2026-03-22"},
	}
	for _, entry := range entries {
		if _, err := s.CreateEntry(entry); err != nil {
			t.Fatalf("create entry: %v", err)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/insights?month=2026-03", nil)
	rec := httptest.NewRecorder()
	app.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	body := rec.Body.String()
	if !strings.Contains(body, "Insight Food") || !strings.Contains(body, "Week 4") {
		t.Fatalf("expected narrative insight content, got %q", body)
	}
}
