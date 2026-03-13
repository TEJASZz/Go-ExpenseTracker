package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

func ParseAmount(input string) (int64, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return 0, errors.New("amount is required")
	}

	if strings.HasPrefix(trimmed, "-") {
		return 0, errors.New("amount must be positive")
	}

	parts := strings.Split(trimmed, ".")
	if len(parts) > 2 {
		return 0, errors.New("amount format is invalid")
	}

	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, errors.New("amount format is invalid")
	}

	frac := int64(0)
	if len(parts) == 2 {
		if len(parts[1]) > 2 {
			return 0, errors.New("amount supports at most 2 decimal places")
		}

		fractional := parts[1]
		if len(fractional) == 1 {
			fractional += "0"
		}
		if len(fractional) == 0 {
			fractional = "00"
		}

		frac, err = strconv.ParseInt(fractional, 10, 64)
		if err != nil {
			return 0, errors.New("amount format is invalid")
		}
	}

	amount := whole*100 + frac
	if amount <= 0 {
		return 0, errors.New("amount must be positive")
	}

	return amount, nil
}

func FormatAmount(amountMinor int64) string {
	if amountMinor < 0 {
		amountMinor = -amountMinor
		return fmt.Sprintf("-%d.%02d", amountMinor/100, amountMinor%100)
	}
	return fmt.Sprintf("%d.%02d", amountMinor/100, amountMinor%100)
}
