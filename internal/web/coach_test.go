package web

import (
	"strings"
	"testing"

	"expense-tracker/internal/domain"
)

func TestBuildCoachSnapshotPrefersReviewQueue(t *testing.T) {
	app, s := newTestApp(t)

	categoryID, err := s.CreateCategory(domain.Category{Name: "Coach Food", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}

	if _, err := s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindExpense,
		Title:       "Lunch",
		AmountMinor: 1250,
		CategoryID:  categoryID,
		EntryDate:   "2026-03-11",
	}); err != nil {
		t.Fatalf("create entry: %v", err)
	}

	snapshot, err := app.buildCoachSnapshot("2026-03")
	if err != nil {
		t.Fatalf("build coach snapshot: %v", err)
	}

	if snapshot.ReviewCount != 1 {
		t.Fatalf("expected one item in review queue, got %+v", snapshot)
	}
	if snapshot.Task.ActionURL != "/review?month=2026-03" {
		t.Fatalf("expected review CTA, got %+v", snapshot.Task)
	}
	if !strings.Contains(snapshot.Task.Title, "Review") {
		t.Fatalf("expected review-oriented title, got %+v", snapshot.Task)
	}
}

func TestBuildCoachSnapshotIncludesMonthInReviewURL(t *testing.T) {
	app, s := newTestApp(t)

	categoryID, err := s.CreateCategory(domain.Category{Name: "Month Link", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}

	if _, err := s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindExpense,
		Title:       "Archived Review",
		AmountMinor: 999,
		CategoryID:  categoryID,
		EntryDate:   "2026-01-05",
	}); err != nil {
		t.Fatalf("create entry: %v", err)
	}

	snapshot, err := app.buildCoachSnapshot("2026-01")
	if err != nil {
		t.Fatalf("build coach snapshot: %v", err)
	}

	if snapshot.Task.ActionURL != "/review?month=2026-01" {
		t.Fatalf("expected month-preserving review url, got %+v", snapshot.Task)
	}
}

func TestBuildCoachSnapshotFallsBackToBudgetSetup(t *testing.T) {
	app, s := newTestApp(t)

	categoryID, err := s.CreateCategory(domain.Category{Name: "Coach Budget", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}

	entryID, err := s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindExpense,
		Title:       "Groceries",
		AmountMinor: 5000,
		CategoryID:  categoryID,
		EntryDate:   "2026-03-07",
	})
	if err != nil {
		t.Fatalf("create entry: %v", err)
	}

	if err := s.ReviewEntry(entryID); err != nil {
		t.Fatalf("review entry: %v", err)
	}

	snapshot, err := app.buildCoachSnapshot("2026-03")
	if err != nil {
		t.Fatalf("build coach snapshot: %v", err)
	}

	if snapshot.MissingBudgetCount == 0 {
		t.Fatalf("expected missing budget guidance, got %+v", snapshot)
	}
	if snapshot.Task.ActionURL != "/budgets?month=2026-03" {
		t.Fatalf("expected budgets CTA, got %+v", snapshot.Task)
	}
}

func TestBuildMonthlyInsightSummarizesSpendingStory(t *testing.T) {
	app, s := newTestApp(t)

	foodID, err := s.CreateCategory(domain.Category{Name: "Story Food", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create food category: %v", err)
	}

	incomeID, err := s.CreateCategory(domain.Category{Name: "Story Salary", Kind: domain.EntryKindIncome})
	if err != nil {
		t.Fatalf("create income category: %v", err)
	}

	entries := []domain.Entry{
		{Kind: domain.EntryKindIncome, Title: "Salary", AmountMinor: 200000, CategoryID: incomeID, EntryDate: "2026-03-01"},
		{Kind: domain.EntryKindExpense, Title: "Food Feb", AmountMinor: 6000, CategoryID: foodID, EntryDate: "2026-02-06"},
		{Kind: domain.EntryKindExpense, Title: "Food Mar 1", AmountMinor: 4000, CategoryID: foodID, EntryDate: "2026-03-03"},
		{Kind: domain.EntryKindExpense, Title: "Food Mar 2", AmountMinor: 7000, CategoryID: foodID, EntryDate: "2026-03-24"},
	}
	for _, entry := range entries {
		if _, err := s.CreateEntry(entry); err != nil {
			t.Fatalf("create entry: %v", err)
		}
	}

	if err := s.UpsertBudget(domain.Budget{
		CategoryID:  foodID,
		Month:       "2026-03",
		AmountMinor: 10000,
	}); err != nil {
		t.Fatalf("upsert budget: %v", err)
	}

	insight, err := app.buildMonthlyInsight("2026-03")
	if err != nil {
		t.Fatalf("build monthly insight: %v", err)
	}

	if !strings.Contains(insight.Narrative, "Story Food") {
		t.Fatalf("expected top category in narrative, got %+v", insight)
	}
	if !strings.Contains(insight.Comparison, "50.00") {
		t.Fatalf("expected month-over-month delta in comparison, got %+v", insight)
	}
	if insight.StrongestWeekLabel != "Week 4" {
		t.Fatalf("expected strongest week to be Week 4, got %+v", insight)
	}
	if len(insight.Highlights) == 0 {
		t.Fatalf("expected highlights, got %+v", insight)
	}
}

func TestBuildMonthlyInsightHandlesIncomeOnlyMonth(t *testing.T) {
	app, s := newTestApp(t)

	incomeID, err := s.CreateCategory(domain.Category{Name: "Only Income", Kind: domain.EntryKindIncome})
	if err != nil {
		t.Fatalf("create income category: %v", err)
	}

	if _, err := s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindIncome,
		Title:       "Salary",
		AmountMinor: 180000,
		CategoryID:  incomeID,
		EntryDate:   "2026-03-01",
	}); err != nil {
		t.Fatalf("create entry: %v", err)
	}

	insight, err := app.buildMonthlyInsight("2026-03")
	if err != nil {
		t.Fatalf("build monthly insight: %v", err)
	}

	if strings.Contains(insight.Narrative, "Week 1") || strings.Contains(insight.Narrative, "your categories") {
		t.Fatalf("expected income-only narrative, got %+v", insight)
	}
}

func TestBuildCoachSnapshotUsesPreferences(t *testing.T) {
	app, s := newTestApp(t)

	if err := s.SaveCoachPreferences(domain.CoachPreferences{
		ReviewDay:           "Friday",
		Tone:                "direct",
		CelebrationsEnabled: false,
	}); err != nil {
		t.Fatalf("save coach preferences: %v", err)
	}

	categoryID, err := s.CreateCategory(domain.Category{Name: "Prefs", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}

	entryID, err := s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindExpense,
		Title:       "Reviewed Entry",
		AmountMinor: 1000,
		CategoryID:  categoryID,
		EntryDate:   "2026-03-08",
	})
	if err != nil {
		t.Fatalf("create entry: %v", err)
	}
	if err := s.ReviewEntry(entryID); err != nil {
		t.Fatalf("review entry: %v", err)
	}
	if err := s.UpsertBudget(domain.Budget{
		CategoryID:  categoryID,
		Month:       "2026-03",
		AmountMinor: 2000,
	}); err != nil {
		t.Fatalf("upsert budget: %v", err)
	}

	snapshot, err := app.buildCoachSnapshot("2026-03")
	if err != nil {
		t.Fatalf("build coach snapshot: %v", err)
	}

	if snapshot.Task.Completed {
		t.Fatalf("expected celebrations preference to disable completed state, got %+v", snapshot.Task)
	}
	if !strings.Contains(snapshot.Task.Description, "Friday") || !strings.Contains(snapshot.Task.Description, "Clear month") {
		t.Fatalf("expected preferences to influence copy, got %+v", snapshot.Task)
	}
}
