package web

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"expense-tracker/internal/config"
	"expense-tracker/internal/domain"
	"expense-tracker/internal/store"
)

//go:embed templates/*.gohtml static/*
var assets embed.FS

type App struct {
	cfg       config.Config
	logger    *slog.Logger
	store     *store.Store
	templates *template.Template
	staticFS  fs.FS
}

type ViewData struct {
	Title           string
	ContentTemplate string
	Currency        string
	CurrentMonth    string
	ErrorMessage    string
	Dashboard       store.DashboardData
	CoachSnapshot   DashboardCoachSnapshot
	ReviewEntries   []store.EntryRow
	Categories      []domain.Category
	Entries         []store.EntryRow
	Summaries       []domain.MonthlySummary
	BudgetStatuses  []store.BudgetStatus
	BudgetRisks     []store.BudgetStatus
	MissingBudgets  int
	Insight         MonthlyInsightView
	FeedbackItems   []domain.FeedbackItem
	CategoryForm    CategoryForm
	EntryForm       EntryForm
	BudgetForm      BudgetForm
	PreferencesForm CoachPreferencesForm
	FeedbackForm    FeedbackForm
	Filters         EntryListFilters
}

type CategoryForm struct {
	ID   int64
	Name string
	Kind string
}

type EntryForm struct {
	ID         int64
	Kind       string
	Title      string
	Amount     string
	CategoryID string
	EntryDate  string
	Notes      string
}

type BudgetForm struct {
	Month      string
	CategoryID string
	Amount     string
}

type CoachPreferencesForm struct {
	ReviewDay           string
	Tone                string
	CelebrationsEnabled bool
}

type FeedbackForm struct {
	Kind    string
	Content string
}

type EntryListFilters struct {
	Month      string
	Kind       string
	CategoryID string
}

func New(cfg config.Config, logger *slog.Logger, dataStore *store.Store) (*App, error) {
	templateSet, err := template.New("layout").Funcs(template.FuncMap{
		"formatMoney":       domain.FormatAmount,
		"formatSignedMoney": formatSignedMoney,
	}).ParseFS(assets, "templates/*.gohtml")
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}

	staticFS, err := fs.Sub(assets, "static")
	if err != nil {
		return nil, fmt.Errorf("load static assets: %w", err)
	}

	return &App{
		cfg:       cfg,
		logger:    logger,
		store:     dataStore,
		templates: templateSet,
		staticFS:  staticFS,
	}, nil
}

func (a *App) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(a.staticFS)))
	mux.HandleFunc("GET /", a.dashboardPage)

	mux.HandleFunc("GET /categories", a.categoriesPage)
	mux.HandleFunc("GET /categories/new", a.categoryNewPage)
	mux.HandleFunc("POST /categories", a.categoryCreate)
	mux.HandleFunc("GET /categories/{id}/edit", a.categoryEditPage)
	mux.HandleFunc("POST /categories/{id}/update", a.categoryUpdate)
	mux.HandleFunc("POST /categories/{id}/delete", a.categoryDelete)

	mux.HandleFunc("GET /entries", a.entriesPage)
	mux.HandleFunc("GET /entries/new", a.entryNewPage)
	mux.HandleFunc("POST /entries", a.entryCreate)
	mux.HandleFunc("GET /entries/{id}/edit", a.entryEditPage)
	mux.HandleFunc("POST /entries/{id}/update", a.entryUpdate)
	mux.HandleFunc("POST /entries/{id}/delete", a.entryDelete)
	mux.HandleFunc("POST /entries/{id}/review", a.entryReview)

	mux.HandleFunc("GET /review", a.reviewPage)
	mux.HandleFunc("GET /insights", a.insightsPage)
	mux.HandleFunc("GET /reports/monthly", a.monthlyReportsPage)
	mux.HandleFunc("GET /budgets", a.budgetsPage)
	mux.HandleFunc("POST /budgets", a.budgetUpsert)
	mux.HandleFunc("GET /settings", a.settingsPage)
	mux.HandleFunc("POST /settings", a.settingsSave)
	mux.HandleFunc("GET /feedback", a.feedbackPage)
	mux.HandleFunc("POST /feedback", a.feedbackCreate)

	return loggingMiddleware(a.logger, mux)
}

func (a *App) dashboardPage(w http.ResponseWriter, r *http.Request) {
	month := normalizedMonth(r.URL.Query().Get("month"))
	dashboard, err := a.store.DashboardSummary(month)
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	coachSnapshot, err := a.buildCoachSnapshot(month)
	if err != nil {
		a.internalError(w, r, err)
		return
	}

	a.render(w, http.StatusOK, ViewData{
		Title:           "Dashboard",
		ContentTemplate: "dashboard_content",
		Currency:        a.cfg.AppCurrency,
		CurrentMonth:    month,
		Dashboard:       dashboard,
		CoachSnapshot:   coachSnapshot,
	})
}

func (a *App) monthlyReportsPage(w http.ResponseWriter, r *http.Request) {
	summaries, err := a.store.MonthlySummaries()
	if err != nil {
		a.internalError(w, r, err)
		return
	}

	a.render(w, http.StatusOK, ViewData{
		Title:           "Monthly Reports",
		ContentTemplate: "reports_monthly_content",
		Currency:        a.cfg.AppCurrency,
		CurrentMonth:    normalizedMonth(""),
		Summaries:       summaries,
	})
}

func (a *App) budgetsPage(w http.ResponseWriter, r *http.Request) {
	month := normalizedMonth(r.URL.Query().Get("month"))
	statuses, err := a.store.ListBudgetStatuses(month)
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	categories, err := a.store.ListCategories(string(domain.EntryKindExpense))
	if err != nil {
		a.internalError(w, r, err)
		return
	}

	a.render(w, http.StatusOK, ViewData{
		Title:           "Budgets",
		ContentTemplate: "budgets_content",
		Currency:        a.cfg.AppCurrency,
		CurrentMonth:    month,
		Categories:      categories,
		BudgetStatuses:  statuses,
		BudgetForm: BudgetForm{
			Month: month,
		},
	})
}

func (a *App) budgetUpsert(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.internalError(w, r, err)
		return
	}

	form := BudgetForm{
		Month:      r.FormValue("month"),
		CategoryID: r.FormValue("category_id"),
		Amount:     r.FormValue("amount"),
	}
	categories, err := a.store.ListCategories(string(domain.EntryKindExpense))
	if err != nil {
		a.internalError(w, r, err)
		return
	}

	categoryID, err := strconv.ParseInt(form.CategoryID, 10, 64)
	if err != nil {
		a.render(w, http.StatusUnprocessableEntity, ViewData{
			Title:           "Budgets",
			ContentTemplate: "budgets_content",
			Currency:        a.cfg.AppCurrency,
			CurrentMonth:    normalizedMonth(form.Month),
			Categories:      categories,
			BudgetForm:      form,
			ErrorMessage:    "Budget category is required",
		})
		return
	}

	amountMinor, err := domain.ParseAmount(form.Amount)
	if err != nil {
		a.render(w, http.StatusUnprocessableEntity, ViewData{
			Title:           "Budgets",
			ContentTemplate: "budgets_content",
			Currency:        a.cfg.AppCurrency,
			CurrentMonth:    normalizedMonth(form.Month),
			Categories:      categories,
			BudgetForm:      form,
			ErrorMessage:    "Budget amount must be a positive value",
		})
		return
	}

	if err := a.store.UpsertBudget(domain.Budget{
		CategoryID:  categoryID,
		Month:       normalizedMonth(form.Month),
		AmountMinor: amountMinor,
	}); err != nil {
		a.render(w, http.StatusUnprocessableEntity, ViewData{
			Title:           "Budgets",
			ContentTemplate: "budgets_content",
			Currency:        a.cfg.AppCurrency,
			CurrentMonth:    normalizedMonth(form.Month),
			Categories:      categories,
			BudgetForm:      form,
			ErrorMessage:    titleCaseError(err.Error()),
		})
		return
	}

	http.Redirect(w, r, "/budgets?month="+normalizedMonth(form.Month), http.StatusSeeOther)
}

func (a *App) render(w http.ResponseWriter, status int, data ViewData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := a.templates.ExecuteTemplate(w, "layout", data); err != nil {
		a.logger.Error("render template", "error", err)
		http.Error(w, "Template rendering failed", http.StatusInternalServerError)
	}
}

func (a *App) internalError(w http.ResponseWriter, r *http.Request, err error) {
	a.logger.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	http.Error(w, "Internal server error", http.StatusInternalServerError)
}

func parseRouteID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return 0, false
	}
	return id, true
}

func normalizedMonth(value string) string {
	if _, err := time.Parse("2006-01", value); err == nil {
		return value
	}
	return time.Now().Format("2006-01")
}

func titleCaseError(message string) string {
	if message == "" {
		return ""
	}
	return strings.ToUpper(message[:1]) + message[1:]
}

func formatSignedMoney(amountMinor int64) string {
	if amountMinor < 0 {
		return "-" + domain.FormatAmount(-amountMinor)
	}
	return domain.FormatAmount(amountMinor)
}

func loggingMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logger.Info("request", "method", r.Method, "path", r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

func notFoundIfNoRows(w http.ResponseWriter, r *http.Request, err error) bool {
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return true
	}
	return false
}
