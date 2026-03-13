package web

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"expense-tracker/internal/domain"
	"expense-tracker/internal/store"
)

func (a *App) entriesPage(w http.ResponseWriter, r *http.Request) {
	filters := EntryListFilters{
		Month:      normalizedMonth(r.URL.Query().Get("month")),
		Kind:       r.URL.Query().Get("kind"),
		CategoryID: r.URL.Query().Get("category_id"),
	}

	filter := store.EntryFilter{Month: filters.Month, Kind: filters.Kind}
	if filters.CategoryID != "" {
		categoryID, err := strconv.ParseInt(filters.CategoryID, 10, 64)
		if err == nil {
			filter.CategoryID = categoryID
		}
	}

	entries, err := a.store.ListEntries(filter)
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	categories, err := a.store.ListCategories("")
	if err != nil {
		a.internalError(w, r, err)
		return
	}

	a.render(w, http.StatusOK, ViewData{
		Title:           "Entries",
		ContentTemplate: "entries_list_content",
		Currency:        a.cfg.AppCurrency,
		CurrentMonth:    filters.Month,
		Entries:         entries,
		Categories:      categories,
		Filters:         filters,
	})
}

func (a *App) entryNewPage(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind == "" {
		kind = string(domain.EntryKindExpense)
	}

	categories, err := a.store.ListCategories(kind)
	if err != nil {
		a.internalError(w, r, err)
		return
	}

	a.render(w, http.StatusOK, ViewData{
		Title:           "New Entry",
		ContentTemplate: "entry_form_content",
		Currency:        a.cfg.AppCurrency,
		CurrentMonth:    normalizedMonth(""),
		Categories:      categories,
		EntryForm: EntryForm{
			Kind:      kind,
			EntryDate: time.Now().Format("2006-01-02"),
		},
	})
}

func (a *App) entryCreate(w http.ResponseWriter, r *http.Request) {
	a.handleEntryUpsert(w, r, 0, true)
}

func (a *App) entryEditPage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseRouteID(w, r)
	if !ok {
		return
	}

	entry, err := a.store.GetEntry(id)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		a.internalError(w, r, err)
		return
	}

	categories, err := a.store.ListCategories(string(entry.Kind))
	if err != nil {
		a.internalError(w, r, err)
		return
	}

	a.render(w, http.StatusOK, ViewData{
		Title:           "Edit Entry",
		ContentTemplate: "entry_form_content",
		Currency:        a.cfg.AppCurrency,
		CurrentMonth:    normalizedMonth(""),
		Categories:      categories,
		EntryForm: EntryForm{
			ID:         entry.ID,
			Kind:       string(entry.Kind),
			Title:      entry.Title,
			Amount:     domain.FormatAmount(entry.AmountMinor),
			CategoryID: strconv.FormatInt(entry.CategoryID, 10),
			EntryDate:  entry.EntryDate,
			Notes:      entry.Notes,
		},
	})
}

func (a *App) entryUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseRouteID(w, r)
	if !ok {
		return
	}
	a.handleEntryUpsert(w, r, id, false)
}

func (a *App) entryDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseRouteID(w, r)
	if !ok {
		return
	}

	if err := a.store.DeleteEntry(id); errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		a.internalError(w, r, err)
		return
	}

	http.Redirect(w, r, "/entries", http.StatusSeeOther)
}

func (a *App) handleEntryUpsert(w http.ResponseWriter, r *http.Request, id int64, create bool) {
	if err := r.ParseForm(); err != nil {
		a.internalError(w, r, err)
		return
	}

	form := EntryForm{
		ID:         id,
		Kind:       r.FormValue("kind"),
		Title:      strings.TrimSpace(r.FormValue("title")),
		Amount:     strings.TrimSpace(r.FormValue("amount")),
		CategoryID: r.FormValue("category_id"),
		EntryDate:  r.FormValue("entry_date"),
		Notes:      strings.TrimSpace(r.FormValue("notes")),
	}

	categories, err := a.store.ListCategories(form.Kind)
	if err != nil {
		a.internalError(w, r, err)
		return
	}

	categoryID, err := strconv.ParseInt(form.CategoryID, 10, 64)
	if err != nil {
		a.renderEntryFormError(w, form, categories, "Entry category is required", create)
		return
	}

	amountMinor, err := domain.ParseAmount(form.Amount)
	if err != nil {
		a.renderEntryFormError(w, form, categories, "Entry amount must be a positive value", create)
		return
	}

	entry := domain.Entry{
		ID:          id,
		Kind:        domain.EntryKind(form.Kind),
		Title:       form.Title,
		AmountMinor: amountMinor,
		CategoryID:  categoryID,
		Notes:       form.Notes,
		EntryDate:   form.EntryDate,
	}

	if err := entry.Validate(); err != nil {
		a.renderEntryFormError(w, form, categories, titleCaseError(err.Error()), create)
		return
	}

	if create {
		if _, err := a.store.CreateEntry(entry); err != nil {
			a.renderEntryFormError(w, form, categories, titleCaseError(err.Error()), true)
			return
		}
	} else {
		if err := a.store.UpdateEntry(entry); errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		} else if err != nil {
			a.renderEntryFormError(w, form, categories, titleCaseError(err.Error()), false)
			return
		}
	}

	http.Redirect(w, r, "/entries", http.StatusSeeOther)
}

func (a *App) renderEntryFormError(w http.ResponseWriter, form EntryForm, categories []domain.Category, message string, create bool) {
	title := "Edit Entry"
	if create {
		title = "New Entry"
	}

	a.render(w, http.StatusUnprocessableEntity, ViewData{
		Title:           title,
		ContentTemplate: "entry_form_content",
		Currency:        a.cfg.AppCurrency,
		CurrentMonth:    normalizedMonth(""),
		Categories:      categories,
		EntryForm:       form,
		ErrorMessage:    message,
	})
}
