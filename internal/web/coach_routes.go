package web

import (
	"database/sql"
	"net/http"
	"strings"

	"expense-tracker/internal/domain"
)

func (a *App) reviewPage(w http.ResponseWriter, r *http.Request) {
	month := normalizedMonth(r.URL.Query().Get("month"))
	reviewEntries, err := a.store.ListUnreviewedEntries(month)
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	coachSnapshot, err := a.buildCoachSnapshot(month)
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	budgetRisks, err := a.store.ListBudgetRisks(month)
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	missingBudgets, err := a.missingBudgetCount(month)
	if err != nil {
		a.internalError(w, r, err)
		return
	}

	a.render(w, http.StatusOK, ViewData{
		Title:           "Review",
		ContentTemplate: "review_content",
		Currency:        a.cfg.AppCurrency,
		CurrentMonth:    month,
		CoachSnapshot:   coachSnapshot,
		ReviewEntries:   reviewEntries,
		BudgetRisks:     budgetRisks,
		MissingBudgets:  missingBudgets,
	})
}

func (a *App) entryReview(w http.ResponseWriter, r *http.Request) {
	id, ok := parseRouteID(w, r)
	if !ok {
		return
	}
	if err := a.store.ReviewEntry(id); err != nil {
		if err == sql.ErrNoRows {
			http.NotFound(w, r)
			return
		}
		a.internalError(w, r, err)
		return
	}

	http.Redirect(w, r, "/review?month="+normalizedMonth(r.URL.Query().Get("month")), http.StatusSeeOther)
}

func (a *App) insightsPage(w http.ResponseWriter, r *http.Request) {
	month := normalizedMonth(r.URL.Query().Get("month"))
	insight, err := a.buildMonthlyInsight(month)
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	summaries, err := a.store.MonthlySummaries()
	if err != nil {
		a.internalError(w, r, err)
		return
	}

	a.render(w, http.StatusOK, ViewData{
		Title:           "Insights",
		ContentTemplate: "insights_content",
		Currency:        a.cfg.AppCurrency,
		CurrentMonth:    month,
		Insight:         insight,
		Summaries:       summaries,
	})
}

func (a *App) settingsPage(w http.ResponseWriter, r *http.Request) {
	prefs, err := a.store.GetCoachPreferences()
	if err != nil {
		a.internalError(w, r, err)
		return
	}

	a.render(w, http.StatusOK, ViewData{
		Title:           "Settings",
		ContentTemplate: "settings_content",
		Currency:        a.cfg.AppCurrency,
		CurrentMonth:    normalizedMonth(""),
		PreferencesForm: CoachPreferencesForm{
			ReviewDay:           prefs.ReviewDay,
			Tone:                prefs.Tone,
			CelebrationsEnabled: prefs.CelebrationsEnabled,
		},
	})
}

func (a *App) settingsSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.internalError(w, r, err)
		return
	}

	form := CoachPreferencesForm{
		ReviewDay:           strings.TrimSpace(r.FormValue("review_day")),
		Tone:                strings.TrimSpace(r.FormValue("tone")),
		CelebrationsEnabled: hasFormValue(r, "celebrations_enabled", "1"),
	}

	err := a.store.SaveCoachPreferences(domain.CoachPreferences{
		ReviewDay:           form.ReviewDay,
		Tone:                form.Tone,
		CelebrationsEnabled: form.CelebrationsEnabled,
	})
	if err != nil {
		a.render(w, http.StatusUnprocessableEntity, ViewData{
			Title:           "Settings",
			ContentTemplate: "settings_content",
			Currency:        a.cfg.AppCurrency,
			CurrentMonth:    normalizedMonth(""),
			PreferencesForm: form,
			ErrorMessage:    titleCaseError(err.Error()),
		})
		return
	}

	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

func (a *App) feedbackPage(w http.ResponseWriter, r *http.Request) {
	items, err := a.store.ListFeedbackItems(20)
	if err != nil {
		a.internalError(w, r, err)
		return
	}

	a.render(w, http.StatusOK, ViewData{
		Title:           "Feedback",
		ContentTemplate: "feedback_content",
		Currency:        a.cfg.AppCurrency,
		CurrentMonth:    normalizedMonth(""),
		FeedbackItems:   items,
		FeedbackForm: FeedbackForm{
			Kind: "idea",
		},
	})
}

func (a *App) feedbackCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.internalError(w, r, err)
		return
	}

	form := FeedbackForm{
		Kind:    strings.TrimSpace(r.FormValue("kind")),
		Content: strings.TrimSpace(r.FormValue("content")),
	}
	if _, err := a.store.CreateFeedbackItem(domain.FeedbackItem{
		Kind:    form.Kind,
		Content: form.Content,
	}); err != nil {
		items, listErr := a.store.ListFeedbackItems(20)
		if listErr != nil {
			a.internalError(w, r, listErr)
			return
		}
		a.render(w, http.StatusUnprocessableEntity, ViewData{
			Title:           "Feedback",
			ContentTemplate: "feedback_content",
			Currency:        a.cfg.AppCurrency,
			CurrentMonth:    normalizedMonth(""),
			FeedbackItems:   items,
			FeedbackForm:    form,
			ErrorMessage:    titleCaseError(err.Error()),
		})
		return
	}

	http.Redirect(w, r, "/feedback", http.StatusSeeOther)
}

func hasFormValue(r *http.Request, key, expected string) bool {
	for _, value := range r.Form[key] {
		if value == expected {
			return true
		}
	}
	return false
}
