package store

import (
	"testing"

	"expense-tracker/internal/domain"
)

func TestReviewWorkflow(t *testing.T) {
	s := newTestStore(t)

	categoryID, err := s.CreateCategory(domain.Category{Name: "Reviewable", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}

	entryID, err := s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindExpense,
		Title:       "Coffee",
		AmountMinor: 450,
		CategoryID:  categoryID,
		EntryDate:   "2026-03-02",
	})
	if err != nil {
		t.Fatalf("create entry: %v", err)
	}

	unreviewed, err := s.ListUnreviewedEntries("2026-03")
	if err != nil {
		t.Fatalf("list unreviewed entries: %v", err)
	}

	if len(unreviewed) != 1 || unreviewed[0].ID != entryID {
		t.Fatalf("expected one unreviewed entry, got %+v", unreviewed)
	}

	if err := s.ReviewEntry(entryID); err != nil {
		t.Fatalf("review entry: %v", err)
	}

	unreviewed, err = s.ListUnreviewedEntries("2026-03")
	if err != nil {
		t.Fatalf("list unreviewed entries after review: %v", err)
	}

	if len(unreviewed) != 0 {
		t.Fatalf("expected review queue to be empty, got %+v", unreviewed)
	}
}

func TestCoachPreferencesDefaultAndSave(t *testing.T) {
	s := newTestStore(t)

	prefs, err := s.GetCoachPreferences()
	if err != nil {
		t.Fatalf("get default preferences: %v", err)
	}

	if prefs.ReviewDay != "Monday" || prefs.Tone != "calm" || !prefs.CelebrationsEnabled {
		t.Fatalf("unexpected default preferences: %+v", prefs)
	}

	err = s.SaveCoachPreferences(domain.CoachPreferences{
		ReviewDay:           "Friday",
		Tone:                "direct",
		CelebrationsEnabled: false,
	})
	if err != nil {
		t.Fatalf("save preferences: %v", err)
	}

	prefs, err = s.GetCoachPreferences()
	if err != nil {
		t.Fatalf("get saved preferences: %v", err)
	}

	if prefs.ReviewDay != "Friday" || prefs.Tone != "direct" || prefs.CelebrationsEnabled {
		t.Fatalf("unexpected saved preferences: %+v", prefs)
	}
}

func TestFeedbackItems(t *testing.T) {
	s := newTestStore(t)

	firstID, err := s.CreateFeedbackItem(domain.FeedbackItem{
		Kind:    "issue",
		Content: "The review queue should explain why an entry matters.",
	})
	if err != nil {
		t.Fatalf("create feedback item: %v", err)
	}

	secondID, err := s.CreateFeedbackItem(domain.FeedbackItem{
		Kind:    "idea",
		Content: "Add a clearer end-of-review success state.",
	})
	if err != nil {
		t.Fatalf("create second feedback item: %v", err)
	}

	items, err := s.ListFeedbackItems(10)
	if err != nil {
		t.Fatalf("list feedback items: %v", err)
	}

	if len(items) != 2 {
		t.Fatalf("expected 2 feedback items, got %d", len(items))
	}

	if items[0].ID != secondID || items[1].ID != firstID {
		t.Fatalf("expected newest first ordering, got %+v", items)
	}
}

func TestBudgetRisksAndCategorySpendingDeltas(t *testing.T) {
	s := newTestStore(t)

	foodID, err := s.CreateCategory(domain.Category{Name: "Food Delta", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create food category: %v", err)
	}
	transportID, err := s.CreateCategory(domain.Category{Name: "Transport Delta", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create transport category: %v", err)
	}

	if err := s.UpsertBudget(domain.Budget{
		CategoryID:  foodID,
		Month:       "2026-03",
		AmountMinor: 10000,
	}); err != nil {
		t.Fatalf("upsert budget: %v", err)
	}

	entries := []domain.Entry{
		{Kind: domain.EntryKindExpense, Title: "Groceries Feb", AmountMinor: 8000, CategoryID: foodID, EntryDate: "2026-02-10"},
		{Kind: domain.EntryKindExpense, Title: "Groceries Mar", AmountMinor: 14000, CategoryID: foodID, EntryDate: "2026-03-10"},
		{Kind: domain.EntryKindExpense, Title: "Bus Mar", AmountMinor: 3000, CategoryID: transportID, EntryDate: "2026-03-12"},
	}
	for _, entry := range entries {
		if _, err := s.CreateEntry(entry); err != nil {
			t.Fatalf("create entry: %v", err)
		}
	}

	risks, err := s.ListBudgetRisks("2026-03")
	if err != nil {
		t.Fatalf("list budget risks: %v", err)
	}

	if len(risks) != 1 || risks[0].CategoryID != foodID || risks[0].RemainingMinor >= 0 {
		t.Fatalf("expected one over-budget category, got %+v", risks)
	}

	deltas, err := s.CategorySpendingDeltas("2026-03")
	if err != nil {
		t.Fatalf("category spending deltas: %v", err)
	}

	if len(deltas) < 2 {
		t.Fatalf("expected category deltas, got %+v", deltas)
	}

	foundFood := false
	for _, delta := range deltas {
		if delta.CategoryID == foodID {
			foundFood = true
			if delta.PreviousTotalMinor != 8000 || delta.CurrentTotalMinor != 14000 || delta.DeltaMinor != 6000 {
				t.Fatalf("unexpected food delta: %+v", delta)
			}
		}
	}

	if !foundFood {
		t.Fatalf("expected food delta in %+v", deltas)
	}
}

func TestWeeklyExpenseTotals(t *testing.T) {
	s := newTestStore(t)

	categoryID, err := s.CreateCategory(domain.Category{Name: "Weekly", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}

	entries := []domain.Entry{
		{Kind: domain.EntryKindExpense, Title: "Week 1", AmountMinor: 1000, CategoryID: categoryID, EntryDate: "2026-03-02"},
		{Kind: domain.EntryKindExpense, Title: "Week 2", AmountMinor: 2000, CategoryID: categoryID, EntryDate: "2026-03-10"},
		{Kind: domain.EntryKindExpense, Title: "Week 5", AmountMinor: 3000, CategoryID: categoryID, EntryDate: "2026-03-30"},
	}
	for _, entry := range entries {
		if _, err := s.CreateEntry(entry); err != nil {
			t.Fatalf("create entry: %v", err)
		}
	}

	weeks, err := s.WeeklyExpenseTotals("2026-03")
	if err != nil {
		t.Fatalf("weekly expense totals: %v", err)
	}

	if len(weeks) != 3 {
		t.Fatalf("expected 3 weekly buckets, got %+v", weeks)
	}

	if weeks[0].Label != "Week 1" || weeks[0].TotalMinor != 1000 {
		t.Fatalf("unexpected first week: %+v", weeks[0])
	}
	if weeks[1].Label != "Week 2" || weeks[1].TotalMinor != 2000 {
		t.Fatalf("unexpected second week: %+v", weeks[1])
	}
	if weeks[2].Label != "Week 5" || weeks[2].TotalMinor != 3000 {
		t.Fatalf("unexpected final week: %+v", weeks[2])
	}
}

func TestUpsertBudgetRejectsInvalidMonth(t *testing.T) {
	s := newTestStore(t)

	categoryID, err := s.CreateCategory(domain.Category{Name: "Invalid Month", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}

	err = s.UpsertBudget(domain.Budget{
		CategoryID:  categoryID,
		Month:       "2026-13",
		AmountMinor: 1000,
	})
	if err == nil {
		t.Fatal("expected invalid month to be rejected")
	}
}
