package web

import (
	"fmt"
	"strings"

	"expense-tracker/internal/domain"
	"expense-tracker/internal/store"
)

type CoachTaskView struct {
	Title       string
	Description string
	ActionLabel string
	ActionURL   string
	Completed   bool
}

type DashboardCoachSnapshot struct {
	Task               CoachTaskView
	ReviewCount        int
	MissingBudgetCount int
	OverBudgetCount    int
}

type MonthlyInsightView struct {
	Month              string
	Narrative          string
	Comparison         string
	StrongestWeekLabel string
	Highlights         []string
}

func (a *App) buildCoachSnapshot(month string) (DashboardCoachSnapshot, error) {
	prefs, err := a.store.GetCoachPreferences()
	if err != nil {
		return DashboardCoachSnapshot{}, err
	}

	unreviewed, err := a.store.ListUnreviewedEntries(month)
	if err != nil {
		return DashboardCoachSnapshot{}, err
	}

	missingBudgetCount, err := a.missingBudgetCount(month)
	if err != nil {
		return DashboardCoachSnapshot{}, err
	}

	risks, err := a.store.ListBudgetRisks(month)
	if err != nil {
		return DashboardCoachSnapshot{}, err
	}

	snapshot := DashboardCoachSnapshot{
		ReviewCount:        len(unreviewed),
		MissingBudgetCount: missingBudgetCount,
		OverBudgetCount:    len(risks),
	}

	switch {
	case len(unreviewed) > 0:
		description := "Clear your review queue so this month stays trustworthy."
		if prefs.Tone == "direct" {
			description = "Clear this month and move on."
		}
		snapshot.Task = CoachTaskView{
			Title:       fmt.Sprintf("Review %d new entr%s", len(unreviewed), pluralSuffix(len(unreviewed), "y", "ies")),
			Description: description,
			ActionLabel: "Open review queue",
			ActionURL:   "/review?month=" + month,
		}
	case missingBudgetCount > 0:
		description := "Budget targets make the coach more useful than a plain ledger."
		if prefs.Tone == "direct" {
			description = "Set budgets so the coach can call out real problems."
		}
		snapshot.Task = CoachTaskView{
			Title:       fmt.Sprintf("Set %d missing budget%s", missingBudgetCount, pluralSuffix(missingBudgetCount, "", "s")),
			Description: description,
			ActionLabel: "Add budgets",
			ActionURL:   "/budgets?month=" + month,
		}
	case len(risks) > 0:
		description := "You have categories that are already over budget this month."
		if prefs.Tone == "direct" {
			description = "You're over budget in one or more categories."
		}
		snapshot.Task = CoachTaskView{
			Title:       fmt.Sprintf("%d budget%s need attention", len(risks), pluralSuffix(len(risks), "", "s")),
			Description: description,
			ActionLabel: "Review budgets",
			ActionURL:   "/budgets?month=" + month,
		}
	default:
		entryCount, err := a.monthEntryCount(month)
		if err != nil {
			return DashboardCoachSnapshot{}, err
		}
		if entryCount == 0 {
			description := "Start with one income or expense entry to let the coach build your monthly picture."
			if prefs.Tone == "direct" {
				description = "Log one entry to start building a useful month."
			}
			snapshot.Task = CoachTaskView{
				Title:       "Add your first entry",
				Description: description,
				ActionLabel: "New entry",
				ActionURL:   "/entries/new",
			}
		} else {
			description := fmt.Sprintf("Everything urgent is handled. Your %s review ritual is up to date.", prefs.ReviewDay)
			if prefs.Tone == "direct" {
				description = fmt.Sprintf("Clear month. %s review is already handled.", prefs.ReviewDay)
			}
			snapshot.Task = CoachTaskView{
				Title:       "Your review queue is clear",
				Description: description,
				ActionLabel: "Open insights",
				ActionURL:   "/insights?month=" + month,
				Completed:   prefs.CelebrationsEnabled,
			}
		}
	}

	return snapshot, nil
}

func (a *App) buildMonthlyInsight(month string) (MonthlyInsightView, error) {
	dashboard, err := a.store.DashboardSummary(month)
	if err != nil {
		return MonthlyInsightView{}, err
	}
	deltas, err := a.store.CategorySpendingDeltas(month)
	if err != nil {
		return MonthlyInsightView{}, err
	}
	weeks, err := a.store.WeeklyExpenseTotals(month)
	if err != nil {
		return MonthlyInsightView{}, err
	}
	risks, err := a.store.ListBudgetRisks(month)
	if err != nil {
		return MonthlyInsightView{}, err
	}

	view := MonthlyInsightView{Month: month}
	if dashboard.TotalIncomeMinor == 0 && dashboard.TotalExpenseMinor == 0 {
		view.Narrative = "No money story yet for this month. Add a few entries and the coach will turn them into a useful summary."
		return view, nil
	}
	if dashboard.TotalExpenseMinor == 0 {
		view.Narrative = fmt.Sprintf(
			"This month was income-only. You brought in %s %s and did not log any expenses yet.",
			a.cfg.AppCurrency,
			formatMoneySigned(dashboard.TotalIncomeMinor),
		)
		view.Highlights = append(view.Highlights,
			fmt.Sprintf("Income: %s %s", a.cfg.AppCurrency, formatMoneySigned(dashboard.TotalIncomeMinor)),
			"No expenses recorded yet.",
		)
		return view, nil
	}

	topCategory := "your categories"
	if len(dashboard.TopCategories) > 0 {
		topCategory = dashboard.TopCategories[0].CategoryName
	}

	view.StrongestWeekLabel = strongestWeekLabel(weeks)
	if view.StrongestWeekLabel == "" {
		view.StrongestWeekLabel = "Week 1"
	}

	view.Narrative = fmt.Sprintf(
		"%s led your spending this month, while %s carried the heaviest expense load. Your net position for %s is %s %s.",
		topCategory,
		view.StrongestWeekLabel,
		month,
		a.cfg.AppCurrency,
		formatMoneySigned(dashboard.NetMinor),
	)

	if comparison := strongestComparison(deltas); comparison != nil {
		view.Comparison = fmt.Sprintf(
			"%s changed by %s %s compared with last month.",
			comparison.CategoryName,
			a.cfg.AppCurrency,
			formatMoneySigned(comparison.DeltaMinor),
		)
	}

	view.Highlights = append(view.Highlights,
		fmt.Sprintf("Income: %s %s", a.cfg.AppCurrency, formatMoneySigned(dashboard.TotalIncomeMinor)),
		fmt.Sprintf("Expenses: %s %s", a.cfg.AppCurrency, formatMoneySigned(dashboard.TotalExpenseMinor)),
	)
	if len(risks) > 0 {
		view.Highlights = append(view.Highlights, fmt.Sprintf("%d budget%s are over target.", len(risks), pluralSuffix(len(risks), "", "s")))
	}
	if comparison := strongestComparison(deltas); comparison != nil {
		view.Highlights = append(view.Highlights, view.Comparison)
	}

	return view, nil
}

func (a *App) missingBudgetCount(month string) (int, error) {
	expenseEntries, err := a.store.ListEntries(store.EntryFilter{
		Month: month,
		Kind:  "expense",
	})
	if err != nil {
		return 0, err
	}
	if len(expenseEntries) == 0 {
		return 0, nil
	}

	statuses, err := a.store.ListBudgetStatuses(month)
	if err != nil {
		return 0, err
	}

	budgeted := make(map[int64]struct{}, len(statuses))
	for _, status := range statuses {
		budgeted[status.CategoryID] = struct{}{}
	}

	missing := make(map[int64]struct{})
	for _, entry := range expenseEntries {
		if _, ok := budgeted[entry.CategoryID]; !ok {
			missing[entry.CategoryID] = struct{}{}
		}
	}

	return len(missing), nil
}

func (a *App) monthEntryCount(month string) (int, error) {
	entries, err := a.store.ListEntries(store.EntryFilter{Month: month})
	if err != nil {
		return 0, err
	}
	return len(entries), nil
}

func strongestWeekLabel(weeks []store.WeeklySpend) string {
	var strongest store.WeeklySpend
	for _, week := range weeks {
		if week.TotalMinor > strongest.TotalMinor {
			strongest = week
		}
	}
	return strongest.Label
}

func strongestComparison(deltas []store.CategorySpendingDelta) *store.CategorySpendingDelta {
	for i := range deltas {
		if deltas[i].DeltaMinor != 0 {
			return &deltas[i]
		}
	}
	return nil
}

func pluralSuffix(count int, singular, plural string) string {
	if count == 1 {
		return singular
	}
	return plural
}

func formatMoneySigned(amountMinor int64) string {
	formatted := strings.TrimPrefix(domain.FormatAmount(absInt64(amountMinor)), "-")
	if amountMinor < 0 {
		return "-" + formatted
	}
	return formatted
}

func absInt64(value int64) int64 {
	if value < 0 {
		return -value
	}
	return value
}
