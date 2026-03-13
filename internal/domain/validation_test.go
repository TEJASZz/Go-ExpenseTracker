package domain

import "testing"

func TestCategoryValidate(t *testing.T) {
	tests := []struct {
		name     string
		category Category
		wantErr  bool
	}{
		{
			name:     "valid expense category",
			category: Category{Name: "Food", Kind: EntryKindExpense},
		},
		{
			name:     "blank name rejected",
			category: Category{Name: "   ", Kind: EntryKindExpense},
			wantErr:  true,
		},
		{
			name:     "invalid kind rejected",
			category: Category{Name: "Food", Kind: EntryKind("other")},
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.category.Validate()
			if tt.wantErr && err == nil {
				t.Fatal("expected validation error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}
}

func TestEntryValidate(t *testing.T) {
	tests := []struct {
		name    string
		entry   Entry
		wantErr bool
	}{
		{
			name: "valid expense entry",
			entry: Entry{
				Kind:        EntryKindExpense,
				Title:       "Lunch",
				AmountMinor: 2500,
				CategoryID:  1,
				EntryDate:   "2026-03-11",
			},
		},
		{
			name: "missing title rejected",
			entry: Entry{
				Kind:        EntryKindExpense,
				AmountMinor: 2500,
				CategoryID:  1,
				EntryDate:   "2026-03-11",
			},
			wantErr: true,
		},
		{
			name: "amount must be positive",
			entry: Entry{
				Kind:        EntryKindExpense,
				Title:       "Lunch",
				AmountMinor: 0,
				CategoryID:  1,
				EntryDate:   "2026-03-11",
			},
			wantErr: true,
		},
		{
			name: "category required",
			entry: Entry{
				Kind:        EntryKindExpense,
				Title:       "Lunch",
				AmountMinor: 2500,
				EntryDate:   "2026-03-11",
			},
			wantErr: true,
		},
		{
			name: "date required",
			entry: Entry{
				Kind:        EntryKindExpense,
				Title:       "Lunch",
				AmountMinor: 2500,
				CategoryID:  1,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.entry.Validate()
			if tt.wantErr && err == nil {
				t.Fatal("expected validation error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}
}
