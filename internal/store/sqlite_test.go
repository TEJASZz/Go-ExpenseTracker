package store

import (
	"path/filepath"
	"testing"

	"expense-tracker/internal/domain"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "expense-tracker.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	t.Cleanup(func() {
		_ = s.Close()
	})

	return s
}

func TestOpenSeedsDefaultCategories(t *testing.T) {
	s := newTestStore(t)

	categories, err := s.ListCategories("")
	if err != nil {
		t.Fatalf("list categories: %v", err)
	}

	if len(categories) < 4 {
		t.Fatalf("expected seeded categories, got %d", len(categories))
	}
}

func TestCategoryCRUD(t *testing.T) {
	s := newTestStore(t)

	id, err := s.CreateCategory(domain.Category{Name: "Books", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}

	category, err := s.GetCategory(id)
	if err != nil {
		t.Fatalf("get category: %v", err)
	}

	if category.Name != "Books" || category.Kind != domain.EntryKindExpense {
		t.Fatalf("unexpected category: %+v", category)
	}

	category.Name = "Learning"
	if err := s.UpdateCategory(category); err != nil {
		t.Fatalf("update category: %v", err)
	}

	updated, err := s.GetCategory(id)
	if err != nil {
		t.Fatalf("get updated category: %v", err)
	}

	if updated.Name != "Learning" {
		t.Fatalf("expected updated name Learning, got %q", updated.Name)
	}

	if err := s.DeleteCategory(id); err != nil {
		t.Fatalf("delete category: %v", err)
	}

	if _, err := s.GetCategory(id); err == nil {
		t.Fatal("expected deleted category lookup to fail")
	}
}

func TestDeleteCategoryFailsWhenEntriesExist(t *testing.T) {
	s := newTestStore(t)

	categoryID, err := s.CreateCategory(domain.Category{Name: "Fuel", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}

	_, err = s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindExpense,
		Title:       "Petrol",
		AmountMinor: 3200,
		CategoryID:  categoryID,
		EntryDate:   "2026-03-11",
	})
	if err != nil {
		t.Fatalf("create entry: %v", err)
	}

	if err := s.DeleteCategory(categoryID); err == nil {
		t.Fatal("expected delete category to fail when entries reference it")
	}
}

func TestEntryCRUDAndFiltering(t *testing.T) {
	s := newTestStore(t)

	incomeCategoryID, err := s.CreateCategory(domain.Category{Name: "Consulting Income", Kind: domain.EntryKindIncome})
	if err != nil {
		t.Fatalf("create income category: %v", err)
	}

	expenseCategoryID, err := s.CreateCategory(domain.Category{Name: "Travel", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create expense category: %v", err)
	}

	incomeID, err := s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindIncome,
		Title:       "Client payment",
		AmountMinor: 150000,
		CategoryID:  incomeCategoryID,
		EntryDate:   "2026-03-01",
	})
	if err != nil {
		t.Fatalf("create income entry: %v", err)
	}

	expenseID, err := s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindExpense,
		Title:       "Train ticket",
		AmountMinor: 2500,
		CategoryID:  expenseCategoryID,
		EntryDate:   "2026-03-10",
	})
	if err != nil {
		t.Fatalf("create expense entry: %v", err)
	}

	entry, err := s.GetEntry(expenseID)
	if err != nil {
		t.Fatalf("get entry: %v", err)
	}

	entry.Title = "Metro card"
	if err := s.UpdateEntry(entry); err != nil {
		t.Fatalf("update entry: %v", err)
	}

	expenseEntries, err := s.ListEntries(EntryFilter{Kind: string(domain.EntryKindExpense), Month: "2026-03"})
	if err != nil {
		t.Fatalf("list entries: %v", err)
	}

	if len(expenseEntries) != 1 || expenseEntries[0].Title != "Metro card" {
		t.Fatalf("unexpected expense entries: %+v", expenseEntries)
	}

	if err := s.DeleteEntry(incomeID); err != nil {
		t.Fatalf("delete entry: %v", err)
	}

	allEntries, err := s.ListEntries(EntryFilter{Month: "2026-03"})
	if err != nil {
		t.Fatalf("list all entries: %v", err)
	}

	if len(allEntries) != 1 {
		t.Fatalf("expected 1 remaining entry, got %d", len(allEntries))
	}
}

func TestDashboardAndMonthlySummaries(t *testing.T) {
	s := newTestStore(t)

	incomeCategoryID, err := s.CreateCategory(domain.Category{Name: "Salary Test", Kind: domain.EntryKindIncome})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}

	expenseCategoryID, err := s.CreateCategory(domain.Category{Name: "Food Test", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}

	_, _ = s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindIncome,
		Title:       "Salary",
		AmountMinor: 200000,
		CategoryID:  incomeCategoryID,
		EntryDate:   "2026-03-01",
	})
	_, _ = s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindExpense,
		Title:       "Groceries",
		AmountMinor: 5000,
		CategoryID:  expenseCategoryID,
		EntryDate:   "2026-03-05",
	})
	_, _ = s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindExpense,
		Title:       "Dinner",
		AmountMinor: 3000,
		CategoryID:  expenseCategoryID,
		EntryDate:   "2026-03-06",
	})

	dashboard, err := s.DashboardSummary("2026-03")
	if err != nil {
		t.Fatalf("dashboard summary: %v", err)
	}

	if dashboard.TotalIncomeMinor != 200000 || dashboard.TotalExpenseMinor != 8000 || dashboard.NetMinor != 192000 {
		t.Fatalf("unexpected dashboard summary: %+v", dashboard)
	}

	if len(dashboard.TopCategories) == 0 || dashboard.TopCategories[0].CategoryName != "Food Test" {
		t.Fatalf("unexpected top categories: %+v", dashboard.TopCategories)
	}

	monthly, err := s.MonthlySummaries()
	if err != nil {
		t.Fatalf("monthly summaries: %v", err)
	}

	if len(monthly) != 1 || monthly[0].Month != "2026-03" {
		t.Fatalf("unexpected monthly summaries: %+v", monthly)
	}
}

func TestBudgets(t *testing.T) {
	s := newTestStore(t)

	categoryID, err := s.CreateCategory(domain.Category{Name: "Health", Kind: domain.EntryKindExpense})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}

	if err := s.UpsertBudget(domain.Budget{
		CategoryID:  categoryID,
		Month:       "2026-03",
		AmountMinor: 10000,
	}); err != nil {
		t.Fatalf("upsert budget: %v", err)
	}

	_, err = s.CreateEntry(domain.Entry{
		Kind:        domain.EntryKindExpense,
		Title:       "Medicine",
		AmountMinor: 4500,
		CategoryID:  categoryID,
		EntryDate:   "2026-03-03",
	})
	if err != nil {
		t.Fatalf("create expense entry: %v", err)
	}

	statuses, err := s.ListBudgetStatuses("2026-03")
	if err != nil {
		t.Fatalf("list budget statuses: %v", err)
	}

	if len(statuses) != 1 {
		t.Fatalf("expected 1 budget status, got %d", len(statuses))
	}

	if statuses[0].BudgetMinor != 10000 || statuses[0].SpentMinor != 4500 || statuses[0].RemainingMinor != 5500 {
		t.Fatalf("unexpected budget status: %+v", statuses[0])
	}
}
