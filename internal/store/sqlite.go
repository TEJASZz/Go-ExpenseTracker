package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"expense-tracker/internal/domain"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

type EntryFilter struct {
	Month      string
	Kind       string
	CategoryID int64
}

type EntryRow struct {
	domain.Entry
	CategoryName string
	ReviewedAt   *time.Time
}

type DashboardData struct {
	Month             string
	TotalIncomeMinor  int64
	TotalExpenseMinor int64
	NetMinor          int64
	RecentEntries     []EntryRow
	TopCategories     []domain.CategorySpend
}

type BudgetStatus struct {
	CategoryID     int64
	CategoryName   string
	Month          string
	BudgetMinor    int64
	SpentMinor     int64
	RemainingMinor int64
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite db: %w", err)
	}

	db.SetMaxOpenConns(1)

	s := &Store{db: db}
	if err := s.bootstrap(); err != nil {
		_ = db.Close()
		return nil, err
	}

	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) bootstrap() error {
	stmts := []string{
		`PRAGMA foreign_keys = ON;`,
		`CREATE TABLE IF NOT EXISTS categories (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			kind TEXT NOT NULL CHECK(kind IN ('income', 'expense')),
			created_at TEXT NOT NULL,
			UNIQUE(name, kind)
		);`,
		`CREATE TABLE IF NOT EXISTS entries (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			kind TEXT NOT NULL CHECK(kind IN ('income', 'expense')),
			title TEXT NOT NULL,
			amount_minor INTEGER NOT NULL CHECK(amount_minor > 0),
			category_id INTEGER NOT NULL,
			notes TEXT NOT NULL DEFAULT '',
			entry_date TEXT NOT NULL,
			reviewed_at TEXT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			FOREIGN KEY(category_id) REFERENCES categories(id) ON DELETE RESTRICT
		);`,
		`CREATE INDEX IF NOT EXISTS idx_entries_entry_date ON entries(entry_date);`,
		`CREATE INDEX IF NOT EXISTS idx_entries_kind ON entries(kind);`,
		`CREATE INDEX IF NOT EXISTS idx_entries_category_id ON entries(category_id);`,
		`CREATE TABLE IF NOT EXISTS budgets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			category_id INTEGER NOT NULL,
			month TEXT NOT NULL,
			amount_minor INTEGER NOT NULL CHECK(amount_minor > 0),
			created_at TEXT NOT NULL,
			UNIQUE(category_id, month),
			FOREIGN KEY(category_id) REFERENCES categories(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS coach_preferences (
			id INTEGER PRIMARY KEY CHECK(id = 1),
			review_day TEXT NOT NULL,
			tone TEXT NOT NULL,
			celebrations_enabled INTEGER NOT NULL DEFAULT 1,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS feedback_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			kind TEXT NOT NULL CHECK(kind IN ('issue', 'idea', 'note')),
			content TEXT NOT NULL,
			created_at TEXT NOT NULL
		);`,
	}

	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("bootstrap schema: %w", err)
		}
	}

	if err := s.ensureColumn("entries", "reviewed_at", "ALTER TABLE entries ADD COLUMN reviewed_at TEXT NULL"); err != nil {
		return err
	}

	return s.seedDefaultCategories()
}

func (s *Store) ensureColumn(table, column, alterStmt string) error {
	rows, err := s.db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return fmt.Errorf("table info for %s: %w", table, err)
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name string
		var dataType string
		var notNull int
		var defaultValue sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &pk); err != nil {
			return fmt.Errorf("scan table info for %s: %w", table, err)
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate table info for %s: %w", table, err)
	}

	if _, err := s.db.Exec(alterStmt); err != nil {
		return fmt.Errorf("add column %s.%s: %w", table, column, err)
	}
	return nil
}

func (s *Store) seedDefaultCategories() error {
	defaults := []domain.Category{
		{Name: "Salary", Kind: domain.EntryKindIncome},
		{Name: "Freelance", Kind: domain.EntryKindIncome},
		{Name: "Food", Kind: domain.EntryKindExpense},
		{Name: "Transport", Kind: domain.EntryKindExpense},
	}

	for _, category := range defaults {
		now := time.Now().UTC().Format(time.RFC3339)
		_, err := s.db.Exec(
			`INSERT OR IGNORE INTO categories (name, kind, created_at) VALUES (?, ?, ?)`,
			category.Name,
			string(category.Kind),
			now,
		)
		if err != nil {
			return fmt.Errorf("seed categories: %w", err)
		}
	}

	return nil
}

func (s *Store) ListCategories(kind string) ([]domain.Category, error) {
	query := `SELECT id, name, kind, created_at FROM categories`
	args := []any{}
	if kind != "" {
		query += ` WHERE kind = ?`
		args = append(args, kind)
	}
	query += ` ORDER BY kind, name`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query categories: %w", err)
	}
	defer rows.Close()

	var categories []domain.Category
	for rows.Next() {
		var c domain.Category
		var createdAt string
		if err := rows.Scan(&c.ID, &c.Name, &c.Kind, &createdAt); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		c.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		categories = append(categories, c)
	}

	return categories, rows.Err()
}

func (s *Store) GetCategory(id int64) (domain.Category, error) {
	var c domain.Category
	var createdAt string
	err := s.db.QueryRow(
		`SELECT id, name, kind, created_at FROM categories WHERE id = ?`,
		id,
	).Scan(&c.ID, &c.Name, &c.Kind, &createdAt)
	if err != nil {
		return domain.Category{}, err
	}
	c.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return c, nil
}

func (s *Store) CreateCategory(category domain.Category) (int64, error) {
	if err := category.Validate(); err != nil {
		return 0, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	result, err := s.db.Exec(
		`INSERT INTO categories (name, kind, created_at) VALUES (?, ?, ?)`,
		strings.TrimSpace(category.Name),
		string(category.Kind),
		now,
	)
	if err != nil {
		return 0, fmt.Errorf("create category: %w", err)
	}

	return result.LastInsertId()
}

func (s *Store) UpdateCategory(category domain.Category) error {
	if err := category.Validate(); err != nil {
		return err
	}

	result, err := s.db.Exec(
		`UPDATE categories SET name = ?, kind = ? WHERE id = ?`,
		strings.TrimSpace(category.Name),
		string(category.Kind),
		category.ID,
	)
	if err != nil {
		return fmt.Errorf("update category: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update category rows: %w", err)
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) DeleteCategory(id int64) error {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(1) FROM entries WHERE category_id = ?`, id).Scan(&count); err != nil {
		return fmt.Errorf("check category usage: %w", err)
	}
	if count > 0 {
		return errors.New("category is in use by entries")
	}

	result, err := s.db.Exec(`DELETE FROM categories WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete category: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete category rows: %w", err)
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) CreateEntry(entry domain.Entry) (int64, error) {
	if err := entry.Validate(); err != nil {
		return 0, err
	}
	if err := s.ensureCategoryKind(entry.CategoryID, entry.Kind); err != nil {
		return 0, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	result, err := s.db.Exec(
		`INSERT INTO entries (kind, title, amount_minor, category_id, notes, entry_date, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		string(entry.Kind),
		strings.TrimSpace(entry.Title),
		entry.AmountMinor,
		entry.CategoryID,
		strings.TrimSpace(entry.Notes),
		entry.EntryDate,
		now,
		now,
	)
	if err != nil {
		return 0, fmt.Errorf("create entry: %w", err)
	}
	return result.LastInsertId()
}

func (s *Store) GetEntry(id int64) (domain.Entry, error) {
	var entry domain.Entry
	var createdAt, updatedAt string
	err := s.db.QueryRow(
		`SELECT id, kind, title, amount_minor, category_id, notes, entry_date, created_at, updated_at
		 FROM entries WHERE id = ?`,
		id,
	).Scan(
		&entry.ID,
		&entry.Kind,
		&entry.Title,
		&entry.AmountMinor,
		&entry.CategoryID,
		&entry.Notes,
		&entry.EntryDate,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return domain.Entry{}, err
	}
	entry.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	entry.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	return entry, nil
}

func (s *Store) UpdateEntry(entry domain.Entry) error {
	if err := entry.Validate(); err != nil {
		return err
	}
	if err := s.ensureCategoryKind(entry.CategoryID, entry.Kind); err != nil {
		return err
	}

	result, err := s.db.Exec(
		`UPDATE entries
		 SET kind = ?, title = ?, amount_minor = ?, category_id = ?, notes = ?, entry_date = ?, updated_at = ?
		 WHERE id = ?`,
		string(entry.Kind),
		strings.TrimSpace(entry.Title),
		entry.AmountMinor,
		entry.CategoryID,
		strings.TrimSpace(entry.Notes),
		entry.EntryDate,
		time.Now().UTC().Format(time.RFC3339),
		entry.ID,
	)
	if err != nil {
		return fmt.Errorf("update entry: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update entry rows: %w", err)
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) DeleteEntry(id int64) error {
	result, err := s.db.Exec(`DELETE FROM entries WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete entry: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete entry rows: %w", err)
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) ListEntries(filter EntryFilter) ([]EntryRow, error) {
	query := `SELECT e.id, e.kind, e.title, e.amount_minor, e.category_id, e.notes, e.entry_date, e.created_at, e.updated_at, e.reviewed_at, c.name
		FROM entries e
		JOIN categories c ON c.id = e.category_id
		WHERE 1 = 1`
	args := []any{}

	if filter.Month != "" {
		query += ` AND substr(e.entry_date, 1, 7) = ?`
		args = append(args, filter.Month)
	}
	if filter.Kind != "" {
		query += ` AND e.kind = ?`
		args = append(args, filter.Kind)
	}
	if filter.CategoryID > 0 {
		query += ` AND e.category_id = ?`
		args = append(args, filter.CategoryID)
	}
	query += ` ORDER BY e.entry_date DESC, e.id DESC`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query entries: %w", err)
	}
	defer rows.Close()

	return scanEntryRows(rows)
}

func (s *Store) DashboardSummary(month string) (DashboardData, error) {
	data := DashboardData{Month: month}

	if err := s.db.QueryRow(
		`SELECT
			COALESCE(SUM(CASE WHEN kind = 'income' THEN amount_minor ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN kind = 'expense' THEN amount_minor ELSE 0 END), 0)
		 FROM entries
		 WHERE substr(entry_date, 1, 7) = ?`,
		month,
	).Scan(&data.TotalIncomeMinor, &data.TotalExpenseMinor); err != nil {
		return DashboardData{}, fmt.Errorf("dashboard totals: %w", err)
	}
	data.NetMinor = data.TotalIncomeMinor - data.TotalExpenseMinor

	recent, err := s.ListEntries(EntryFilter{Month: month})
	if err != nil {
		return DashboardData{}, err
	}
	if len(recent) > 5 {
		recent = recent[:5]
	}
	data.RecentEntries = recent

	topRows, err := s.db.Query(
		`SELECT c.name, COALESCE(SUM(e.amount_minor), 0) AS total
		 FROM entries e
		 JOIN categories c ON c.id = e.category_id
		 WHERE e.kind = 'expense' AND substr(e.entry_date, 1, 7) = ?
		 GROUP BY c.id, c.name
		 ORDER BY total DESC, c.name ASC
		 LIMIT 5`,
		month,
	)
	if err != nil {
		return DashboardData{}, fmt.Errorf("query top categories: %w", err)
	}
	defer topRows.Close()

	for topRows.Next() {
		var spend domain.CategorySpend
		if err := topRows.Scan(&spend.CategoryName, &spend.TotalMinor); err != nil {
			return DashboardData{}, fmt.Errorf("scan top categories: %w", err)
		}
		data.TopCategories = append(data.TopCategories, spend)
	}

	return data, topRows.Err()
}

func (s *Store) MonthlySummaries() ([]domain.MonthlySummary, error) {
	rows, err := s.db.Query(
		`SELECT
			substr(entry_date, 1, 7) AS month,
			COALESCE(SUM(CASE WHEN kind = 'income' THEN amount_minor ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN kind = 'expense' THEN amount_minor ELSE 0 END), 0)
		 FROM entries
		 GROUP BY month
		 ORDER BY month DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("query monthly summaries: %w", err)
	}
	defer rows.Close()

	var summaries []domain.MonthlySummary
	for rows.Next() {
		var summary domain.MonthlySummary
		if err := rows.Scan(&summary.Month, &summary.TotalIncomeMinor, &summary.TotalExpenseMinor); err != nil {
			return nil, fmt.Errorf("scan monthly summary: %w", err)
		}
		summary.NetMinor = summary.TotalIncomeMinor - summary.TotalExpenseMinor
		summaries = append(summaries, summary)
	}

	return summaries, rows.Err()
}

func (s *Store) UpsertBudget(budget domain.Budget) error {
	if budget.CategoryID <= 0 {
		return errors.New("budget category is required")
	}
	if _, err := time.Parse("2006-01", budget.Month); err != nil {
		return errors.New("budget month must be YYYY-MM")
	}
	if budget.AmountMinor <= 0 {
		return errors.New("budget amount must be positive")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(
		`INSERT INTO budgets (category_id, month, amount_minor, created_at)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(category_id, month) DO UPDATE SET amount_minor = excluded.amount_minor`,
		budget.CategoryID,
		budget.Month,
		budget.AmountMinor,
		now,
	)
	if err != nil {
		return fmt.Errorf("upsert budget: %w", err)
	}
	return nil
}

func (s *Store) ListBudgetStatuses(month string) ([]BudgetStatus, error) {
	rows, err := s.db.Query(
		`SELECT
			b.category_id,
			c.name,
			b.month,
			b.amount_minor,
			COALESCE(SUM(e.amount_minor), 0) AS spent
		 FROM budgets b
		 JOIN categories c ON c.id = b.category_id
		 LEFT JOIN entries e
		 	ON e.category_id = b.category_id
			AND e.kind = 'expense'
			AND substr(e.entry_date, 1, 7) = b.month
		 WHERE b.month = ?
		 GROUP BY b.category_id, c.name, b.month, b.amount_minor
		 ORDER BY c.name`,
		month,
	)
	if err != nil {
		return nil, fmt.Errorf("query budget statuses: %w", err)
	}
	defer rows.Close()

	var statuses []BudgetStatus
	for rows.Next() {
		var status BudgetStatus
		if err := rows.Scan(
			&status.CategoryID,
			&status.CategoryName,
			&status.Month,
			&status.BudgetMinor,
			&status.SpentMinor,
		); err != nil {
			return nil, fmt.Errorf("scan budget status: %w", err)
		}
		status.RemainingMinor = status.BudgetMinor - status.SpentMinor
		statuses = append(statuses, status)
	}

	return statuses, rows.Err()
}

func (s *Store) ensureCategoryKind(categoryID int64, kind domain.EntryKind) error {
	category, err := s.GetCategory(categoryID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("category does not exist")
		}
		return err
	}
	if category.Kind != kind {
		return errors.New("entry kind must match category kind")
	}
	return nil
}

func scanEntryRows(rows *sql.Rows) ([]EntryRow, error) {
	var entries []EntryRow
	for rows.Next() {
		var row EntryRow
		var createdAt string
		var updatedAt string
		var reviewedAt sql.NullString
		if err := rows.Scan(
			&row.ID,
			&row.Kind,
			&row.Title,
			&row.AmountMinor,
			&row.CategoryID,
			&row.Notes,
			&row.EntryDate,
			&createdAt,
			&updatedAt,
			&reviewedAt,
			&row.CategoryName,
		); err != nil {
			return nil, fmt.Errorf("scan entry: %w", err)
		}
		row.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		row.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
		if reviewedAt.Valid {
			parsed, err := time.Parse(time.RFC3339, reviewedAt.String)
			if err == nil {
				row.ReviewedAt = &parsed
			}
		}
		entries = append(entries, row)
	}

	return entries, rows.Err()
}
