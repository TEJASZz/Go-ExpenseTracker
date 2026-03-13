package domain

import (
	"errors"
	"strings"
	"time"
)

type EntryKind string

const (
	EntryKindIncome  EntryKind = "income"
	EntryKindExpense EntryKind = "expense"
)

func (k EntryKind) Valid() bool {
	return k == EntryKindIncome || k == EntryKindExpense
}

type Category struct {
	ID        int64
	Name      string
	Kind      EntryKind
	CreatedAt time.Time
}

func (c Category) Validate() error {
	if strings.TrimSpace(c.Name) == "" {
		return errors.New("category name is required")
	}
	if !c.Kind.Valid() {
		return errors.New("category kind is invalid")
	}
	return nil
}

type Entry struct {
	ID          int64
	Kind        EntryKind
	Title       string
	AmountMinor int64
	CategoryID  int64
	Notes       string
	EntryDate   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (e Entry) Validate() error {
	if !e.Kind.Valid() {
		return errors.New("entry kind is invalid")
	}
	if strings.TrimSpace(e.Title) == "" {
		return errors.New("entry title is required")
	}
	if e.AmountMinor <= 0 {
		return errors.New("entry amount must be positive")
	}
	if e.CategoryID <= 0 {
		return errors.New("entry category is required")
	}
	if strings.TrimSpace(e.EntryDate) == "" {
		return errors.New("entry date is required")
	}
	if _, err := time.Parse("2006-01-02", e.EntryDate); err != nil {
		return errors.New("entry date must be YYYY-MM-DD")
	}
	return nil
}

type Budget struct {
	ID          int64
	CategoryID  int64
	Month       string
	AmountMinor int64
	CreatedAt   time.Time
}

type CoachPreferences struct {
	ReviewDay           string
	Tone                string
	CelebrationsEnabled bool
}

type FeedbackItem struct {
	ID        int64
	Kind      string
	Content   string
	CreatedAt time.Time
}

type MonthlySummary struct {
	Month             string
	TotalIncomeMinor  int64
	TotalExpenseMinor int64
	NetMinor          int64
}

type CategorySpend struct {
	CategoryName string
	TotalMinor   int64
}
