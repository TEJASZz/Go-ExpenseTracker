package web

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"expense-tracker/internal/domain"
)

func (a *App) categoriesPage(w http.ResponseWriter, r *http.Request) {
	categories, err := a.store.ListCategories("")
	if err != nil {
		a.internalError(w, r, err)
		return
	}

	a.render(w, http.StatusOK, ViewData{
		Title:           "Categories",
		ContentTemplate: "categories_list_content",
		Currency:        a.cfg.AppCurrency,
		CurrentMonth:    normalizedMonth(""),
		Categories:      categories,
	})
}

func (a *App) categoryNewPage(w http.ResponseWriter, r *http.Request) {
	a.render(w, http.StatusOK, ViewData{
		Title:           "New Category",
		ContentTemplate: "category_form_content",
		Currency:        a.cfg.AppCurrency,
		CurrentMonth:    normalizedMonth(""),
		CategoryForm:    CategoryForm{Kind: string(domain.EntryKindExpense)},
	})
}

func (a *App) categoryCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.internalError(w, r, err)
		return
	}

	form := CategoryForm{
		Name: strings.TrimSpace(r.FormValue("name")),
		Kind: r.FormValue("kind"),
	}

	category := domain.Category{Name: form.Name, Kind: domain.EntryKind(form.Kind)}
	if err := category.Validate(); err != nil {
		a.renderCategoryForm(w, http.StatusUnprocessableEntity, "New Category", form, titleCaseError(err.Error()))
		return
	}

	if _, err := a.store.CreateCategory(category); err != nil {
		a.renderCategoryForm(w, http.StatusUnprocessableEntity, "New Category", form, titleCaseError(err.Error()))
		return
	}

	http.Redirect(w, r, "/categories", http.StatusSeeOther)
}

func (a *App) categoryEditPage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseRouteID(w, r)
	if !ok {
		return
	}

	category, err := a.store.GetCategory(id)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		a.internalError(w, r, err)
		return
	}

	a.renderCategoryForm(w, http.StatusOK, "Edit Category", CategoryForm{
		ID:   category.ID,
		Name: category.Name,
		Kind: string(category.Kind),
	}, "")
}

func (a *App) categoryUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseRouteID(w, r)
	if !ok {
		return
	}

	if err := r.ParseForm(); err != nil {
		a.internalError(w, r, err)
		return
	}

	form := CategoryForm{
		ID:   id,
		Name: strings.TrimSpace(r.FormValue("name")),
		Kind: r.FormValue("kind"),
	}

	category := domain.Category{ID: form.ID, Name: form.Name, Kind: domain.EntryKind(form.Kind)}
	if err := category.Validate(); err != nil {
		a.renderCategoryForm(w, http.StatusUnprocessableEntity, "Edit Category", form, titleCaseError(err.Error()))
		return
	}

	if err := a.store.UpdateCategory(category); errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		a.renderCategoryForm(w, http.StatusUnprocessableEntity, "Edit Category", form, titleCaseError(err.Error()))
		return
	}

	http.Redirect(w, r, "/categories", http.StatusSeeOther)
}

func (a *App) categoryDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseRouteID(w, r)
	if !ok {
		return
	}

	if err := a.store.DeleteCategory(id); errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		categories, listErr := a.store.ListCategories("")
		if listErr != nil {
			a.internalError(w, r, listErr)
			return
		}
		a.render(w, http.StatusUnprocessableEntity, ViewData{
			Title:           "Categories",
			ContentTemplate: "categories_list_content",
			Currency:        a.cfg.AppCurrency,
			CurrentMonth:    normalizedMonth(""),
			Categories:      categories,
			ErrorMessage:    titleCaseError(err.Error()),
		})
		return
	}

	http.Redirect(w, r, "/categories", http.StatusSeeOther)
}

func (a *App) renderCategoryForm(w http.ResponseWriter, status int, title string, form CategoryForm, errorMessage string) {
	a.render(w, status, ViewData{
		Title:           title,
		ContentTemplate: "category_form_content",
		Currency:        a.cfg.AppCurrency,
		CurrentMonth:    normalizedMonth(""),
		CategoryForm:    form,
		ErrorMessage:    errorMessage,
	})
}
