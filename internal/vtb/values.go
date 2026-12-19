package vtb

import (
	"errors"
	"time"
)

// ErrInvalidPDF is returned when the input cannot be parsed as a valid PDF structure.
var ErrInvalidPDF = errors.New("vtb: invalid PDF")

// ErrUnsupportedFormat is returned when an unsupported format is encountered.
var ErrUnsupportedFormat = errors.New("vtb: unsupported format")

// Operation represents a single bank operation from a VTB statement.
type Operation struct {
	Processed         time.Time
	SourceSequence    int
	Date              time.Time
	SourceDescription string
	AmountKopecks     int64
	BalanceKopecks    *int64
	PageNumber        int
}

// Statement represents a complete bank statement document.
type Statement struct {
	Account                         string
	Fees                            int64
	Period                          [2]string
	DeclaredIncome, DeclaredExpense int64
	Operations                      []Operation
	OpeningBalanceKopecks           int64
	ClosingBalanceKopecks           int64
	IncomeKopecks                   int64
	ExpenseKopecks                  int64
	DiffKopecks                     int64
	Reconciled                      bool
}

// parseDate parses a date string in dd.mm.yyyy or yyyy-mm-dd format.
func parseDate(s string) (time.Time, error) {
	if len(s) < 10 {
		return time.Time{}, ErrUnsupportedFormat
	}

	// Try dd.mm.yyyy first
	if s[2] == '.' && s[5] == '.' {
		t, err := time.Parse("02.01.2006", s)
		if err != nil {
			return time.Time{}, ErrUnsupportedFormat
		}
		return t, nil
	}

	// Try yyyy-mm-dd
	if s[4] == '-' && s[7] == '-' {
		t, err := time.Parse("2006-01-02", s)
		if err != nil {
			return time.Time{}, ErrUnsupportedFormat
		}
		return t, nil
	}

	return time.Time{}, ErrUnsupportedFormat
}
