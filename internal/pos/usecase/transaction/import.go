// Package transaction - CSV import
package transaction

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/pos/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// CSVImportResult
type CSVImportResult struct {
	BatchID   uuid.UUID
	TotalRows int
	Imported  int
	Skipped   int // duplicate
	Failed    int // error
	Errors    []string
}

// ImportCSV — بارگذاری تراکنش‌های POS از CSV
//
// ستون‌های انتظار:
//
//	date, time, amount, reference_number, terminal_ref, card_mask, description
//
// (ستون اول می‌تواند تاریخ شمسی یا میلادی باشد)
func (uc *UseCase) ImportCSV(
	ctx context.Context, tenantID, deviceID, userID uuid.UUID,
	body io.Reader,
) (*CSVImportResult, error) {
	device, err := uc.repo.GetDevice(ctx, tenantID, deviceID)
	if err != nil {
		return nil, err
	}
	if !device.IsActive {
		return nil, apperror.New("DEVICE_INACTIVE",
			"دستگاه POS غیرفعال است", 400)
	}

	reader := csv.NewReader(body)
	reader.FieldsPerRecord = -1 // flexible columns

	batchID := uuid.New()
	result := &CSVImportResult{BatchID: batchID}

	// ساخت account هایی که برای ژورنال نیاز است (یکبار)
	receivableID, revenueID, err := uc.resolveAccounts(ctx, tenantID, device)
	if err != nil {
		return result, err
	}
	_ = receivableID
	_ = revenueID

	rowNum := 0
	headerSeen := false
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("خطای پارس: %v", err))
			break
		}
		rowNum++

		// header
		if !headerSeen {
			headerSeen = true
			first := strings.ToLower(strings.TrimSpace(row[0]))
			if first == "date" || first == "تاریخ" || strings.Contains(first, "date") {
				continue
			}
			// ردیف اول داده است
		}

		result.TotalRows++
		if len(row) < 3 {
			result.Failed++
			result.Errors = append(result.Errors,
				fmt.Sprintf("ردیف %d: ستون‌های ناکافی", rowNum))
			continue
		}

		// parse date
		dateStr := strings.TrimSpace(row[0])
		txDate, err := parseDate(dateStr)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors,
				fmt.Sprintf("ردیف %d: تاریخ نامعتبر: %s", rowNum, dateStr))
			continue
		}

		// time (optional)
		var txTime *time.Time
		if len(row) > 1 {
			timeStr := strings.TrimSpace(row[1])
			if timeStr != "" {
				if t, err := parseTime(timeStr); err == nil {
					txTime = &t
				}
			}
		}

		// amount
		amtCol := 2
		amtStr := strings.TrimSpace(strings.ReplaceAll(row[amtCol], ",", ""))
		amt, err := decimal.NewFromString(amtStr)
		if err != nil || !amt.IsPositive() {
			result.Failed++
			result.Errors = append(result.Errors,
				fmt.Sprintf("ردیف %d: مبلغ نامعتبر: %s", rowNum, amtStr))
			continue
		}

		// reference_number, terminal_ref, card_mask, description
		refNum := ""
		termRef := ""
		cardMask := ""
		desc := ""
		if len(row) > 3 {
			refNum = strings.TrimSpace(row[3])
		}
		if len(row) > 4 {
			termRef = strings.TrimSpace(row[4])
		}
		if len(row) > 5 {
			cardMask = strings.TrimSpace(row[5])
		}
		if len(row) > 6 {
			desc = strings.TrimSpace(row[6])
		}

		// fiscal year
		fyID, err := uc.findActiveFiscalYear(ctx, tenantID, txDate)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors,
				fmt.Sprintf("ردیف %d: %s", rowNum, err.Error()))
			continue
		}

		// ساخت تراکنش
		_, err = uc.Create(ctx, &domain.CreateTransactionInput{
			TenantID:        tenantID,
			FiscalYearID:    fyID,
			DeviceID:        deviceID,
			TransactionDate: txDate,
			TransactionTime: txTime,
			Amount:          amt,
			ReferenceNumber: refNum,
			TerminalRef:     termRef,
			CardMask:        cardMask,
			Description:     desc,
			ImportedFrom:    domain.ImportFile,
			ImportBatchID:   &batchID,
			CreatedBy:       userID,
		})
		if err != nil {
			if appErr, ok := err.(*apperror.AppError); ok && appErr.Code == "DUPLICATE_TX" {
				result.Skipped++
				continue
			}
			result.Failed++
			result.Errors = append(result.Errors,
				fmt.Sprintf("ردیف %d: %s", rowNum, err.Error()))
			continue
		}
		result.Imported++
	}
	return result, nil
}

func parseDate(s string) (time.Time, error) {
	formats := []string{
		"2006-01-02",
		"2006/01/02",
		"02/01/2006",
		"02-01-2006",
	}
	for _, f := range formats {
		if t, err := time.Parse(f, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date format: %s", s)
}

func parseTime(s string) (time.Time, error) {
	formats := []string{"15:04:05", "15:04"}
	for _, f := range formats {
		if t, err := time.Parse(f, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid time format: %s", s)
}

// suppress unused
var _ = strconv.Atoi
