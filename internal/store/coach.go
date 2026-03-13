package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"expense-tracker/internal/domain"
)

type CategorySpendingDelta struct {
	CategoryID         int64
	CategoryName       string
	CurrentTotalMinor  int64
	PreviousTotalMinor int64
	DeltaMinor         int64
}

type WeeklySpend struct {
	WeekIndex  int
	Label      string
	TotalMinor int64
}

func defaultCoachPreferences() domain.CoachPreferences {
	return domain.CoachPreferences{
		ReviewDay:           "Monday",
		Tone:                "calm",
		CelebrationsEnabled: true,
	}
}

func (s *Store) ListUnreviewedEntries(month string) ([]EntryRow, error) {
	rows, err := s.db.Query(
		`SELECT e.id, e.kind, e.title, e.amount_minor, e.category_id, e.notes, e.entry_date, e.created_at, e.updated_at, e.reviewed_at, c.name
		 FROM entries e
		 JOIN categories c ON c.id = e.category_id
		 WHERE substr(e.entry_date, 1, 7) = ? AND e.reviewed_at IS NULL
		 ORDER BY e.entry_date DESC, e.id DESC`,
		month,
	)
	if err != nil {
		return nil, fmt.Errorf("query unreviewed entries: %w", err)
	}
	defer rows.Close()

	return scanEntryRows(rows)
}

func (s *Store) ReviewEntry(id int64) error {
	now := time.Now().UTC().Format(time.RFC3339)
	result, err := s.db.Exec(
		`UPDATE entries SET reviewed_at = ?, updated_at = ? WHERE id = ?`,
		now,
		now,
		id,
	)
	if err != nil {
		return fmt.Errorf("review entry: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("review entry rows: %w", err)
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) GetCoachPreferences() (domain.CoachPreferences, error) {
	defaults := defaultCoachPreferences()

	var prefs domain.CoachPreferences
	var celebrations int
	err := s.db.QueryRow(
		`SELECT review_day, tone, celebrations_enabled FROM coach_preferences WHERE id = 1`,
	).Scan(&prefs.ReviewDay, &prefs.Tone, &celebrations)
	if errors.Is(err, sql.ErrNoRows) {
		return defaults, nil
	}
	if err != nil {
		return domain.CoachPreferences{}, fmt.Errorf("get coach preferences: %w", err)
	}

	prefs.CelebrationsEnabled = celebrations == 1
	if prefs.ReviewDay == "" {
		prefs.ReviewDay = defaults.ReviewDay
	}
	if prefs.Tone == "" {
		prefs.Tone = defaults.Tone
	}
	return prefs, nil
}

func (s *Store) SaveCoachPreferences(prefs domain.CoachPreferences) error {
	prefs.ReviewDay = strings.TrimSpace(prefs.ReviewDay)
	prefs.Tone = strings.TrimSpace(prefs.Tone)
	if prefs.ReviewDay == "" {
		return errors.New("review day is required")
	}
	if prefs.Tone == "" {
		return errors.New("tone is required")
	}

	_, err := s.db.Exec(
		`INSERT INTO coach_preferences (id, review_day, tone, celebrations_enabled, updated_at)
		 VALUES (1, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE
		 SET review_day = excluded.review_day,
		     tone = excluded.tone,
		     celebrations_enabled = excluded.celebrations_enabled,
		     updated_at = excluded.updated_at`,
		prefs.ReviewDay,
		prefs.Tone,
		boolToInt(prefs.CelebrationsEnabled),
		time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("save coach preferences: %w", err)
	}
	return nil
}

func (s *Store) CreateFeedbackItem(item domain.FeedbackItem) (int64, error) {
	item.Kind = strings.TrimSpace(item.Kind)
	item.Content = strings.TrimSpace(item.Content)
	if item.Kind == "" {
		return 0, errors.New("feedback kind is required")
	}
	if item.Content == "" {
		return 0, errors.New("feedback content is required")
	}

	result, err := s.db.Exec(
		`INSERT INTO feedback_items (kind, content, created_at) VALUES (?, ?, ?)`,
		item.Kind,
		item.Content,
		time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return 0, fmt.Errorf("create feedback item: %w", err)
	}
	return result.LastInsertId()
}

func (s *Store) ListFeedbackItems(limit int) ([]domain.FeedbackItem, error) {
	if limit <= 0 {
		limit = 20
	}

	rows, err := s.db.Query(
		`SELECT id, kind, content, created_at
		 FROM feedback_items
		 ORDER BY id DESC
		 LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list feedback items: %w", err)
	}
	defer rows.Close()

	var items []domain.FeedbackItem
	for rows.Next() {
		var item domain.FeedbackItem
		var createdAt string
		if err := rows.Scan(&item.ID, &item.Kind, &item.Content, &createdAt); err != nil {
			return nil, fmt.Errorf("scan feedback item: %w", err)
		}
		item.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		items = append(items, item)
	}

	return items, rows.Err()
}

func (s *Store) ListBudgetRisks(month string) ([]BudgetStatus, error) {
	statuses, err := s.ListBudgetStatuses(month)
	if err != nil {
		return nil, err
	}

	var risks []BudgetStatus
	for _, status := range statuses {
		if status.RemainingMinor < 0 {
			risks = append(risks, status)
		}
	}
	return risks, nil
}

func (s *Store) CategorySpendingDeltas(month string) ([]CategorySpendingDelta, error) {
	previousMonth, err := priorMonth(month)
	if err != nil {
		return nil, err
	}

	rows, err := s.db.Query(
		`SELECT
			c.id,
			c.name,
			COALESCE(SUM(CASE WHEN substr(e.entry_date, 1, 7) = ? THEN e.amount_minor ELSE 0 END), 0) AS current_total,
			COALESCE(SUM(CASE WHEN substr(e.entry_date, 1, 7) = ? THEN e.amount_minor ELSE 0 END), 0) AS previous_total
		 FROM categories c
		 LEFT JOIN entries e
		 	ON e.category_id = c.id
			AND e.kind = 'expense'
		 WHERE c.kind = 'expense'
		 GROUP BY c.id, c.name
		 HAVING current_total > 0 OR previous_total > 0
		 ORDER BY ABS(current_total - previous_total) DESC, c.name ASC`,
		month,
		previousMonth,
	)
	if err != nil {
		return nil, fmt.Errorf("category spending deltas: %w", err)
	}
	defer rows.Close()

	var deltas []CategorySpendingDelta
	for rows.Next() {
		var delta CategorySpendingDelta
		if err := rows.Scan(
			&delta.CategoryID,
			&delta.CategoryName,
			&delta.CurrentTotalMinor,
			&delta.PreviousTotalMinor,
		); err != nil {
			return nil, fmt.Errorf("scan category spending delta: %w", err)
		}
		delta.DeltaMinor = delta.CurrentTotalMinor - delta.PreviousTotalMinor
		deltas = append(deltas, delta)
	}

	return deltas, rows.Err()
}

func (s *Store) WeeklyExpenseTotals(month string) ([]WeeklySpend, error) {
	rows, err := s.db.Query(
		`SELECT
			((CAST(substr(entry_date, 9, 2) AS INTEGER) - 1) / 7) + 1 AS week_index,
			COALESCE(SUM(amount_minor), 0) AS total
		 FROM entries
		 WHERE kind = 'expense' AND substr(entry_date, 1, 7) = ?
		 GROUP BY week_index
		 ORDER BY week_index`,
		month,
	)
	if err != nil {
		return nil, fmt.Errorf("weekly expense totals: %w", err)
	}
	defer rows.Close()

	var weeks []WeeklySpend
	for rows.Next() {
		var week WeeklySpend
		if err := rows.Scan(&week.WeekIndex, &week.TotalMinor); err != nil {
			return nil, fmt.Errorf("scan weekly expense total: %w", err)
		}
		week.Label = fmt.Sprintf("Week %d", week.WeekIndex)
		weeks = append(weeks, week)
	}

	return weeks, rows.Err()
}

func priorMonth(month string) (string, error) {
	parsed, err := time.Parse("2006-01", month)
	if err != nil {
		return "", fmt.Errorf("parse month: %w", err)
	}
	return parsed.AddDate(0, -1, 0).Format("2006-01"), nil
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
