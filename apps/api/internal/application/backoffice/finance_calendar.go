package backoffice

import (
	"fmt"
	"slices"
	"time"
	_ "time/tzdata"

	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
)

func validCalendarNumbers(values []int, low, high int) bool {
	seen := map[int]bool{}
	for _, value := range values {
		if value < low || value > high || seen[value] {
			return false
		}
		seen[value] = true
	}
	return true
}

func workingFinanceDay(day time.Time, weekdays []int, holidays []string) bool {
	if len(weekdays) == 0 {
		weekdays = []int{1, 2, 3, 4, 5}
	}
	return slices.Contains(weekdays, int(day.Weekday())) && !slices.Contains(holidays, day.Format(time.DateOnly))
}

func scheduledFinanceDue(contract finance.GatewayContract, occurred time.Time) (*time.Time, error) {
	if contract.DueDays == nil && len(contract.SettlementWeekdays) == 0 && len(contract.SettlementMonthDays) == 0 {
		return nil, nil
	}
	location := time.UTC
	if contract.TimeZone != "" {
		var err error
		location, err = time.LoadLocation(contract.TimeZone)
		if err != nil {
			return nil, err
		}
	}
	base := occurred.In(location)
	if contract.CutoffHour != nil && base.Hour() >= *contract.CutoffHour {
		base = base.AddDate(0, 0, 1)
	}
	days := 0
	if contract.DueDays != nil {
		days = *contract.DueDays
	}
	if days < 0 || days > 366 {
		return nil, ErrInvalid
	}
	working := func(day time.Time) bool {
		return workingFinanceDay(day, contract.WorkingWeekdays, contract.Holidays)
	}
	if contract.DueDayBasis == finance.DueWorking {
		for searched := 0; days > 0 && searched < 3000; searched++ {
			base = base.AddDate(0, 0, 1)
			if working(base) {
				days--
			}
		}
		if days > 0 {
			return nil, fmt.Errorf("روز کاری برای سررسید پیدا نشد")
		}
	} else {
		base = base.AddDate(0, 0, days)
	}
	if len(contract.SettlementWeekdays) == 0 && len(contract.SettlementMonthDays) == 0 {
		if contract.HolidayPolicy != "next_working_day" {
			return &base, nil
		}
		for i := 0; i < 400; i++ {
			if working(base) {
				return &base, nil
			}
			base = base.AddDate(0, 0, 1)
		}
		return nil, fmt.Errorf("روز کاری برای سررسید پیدا نشد")
	}
	candidate := base
	if len(contract.WorkingWeekdays) == 0 && len(contract.SettlementMonthDays) == 0 && contract.HolidayPolicy == "" {
		// Preserve the starting boundary used by previously stored weekly contracts.
		candidate = candidate.AddDate(0, 0, 1)
	}
	for i := 0; i < 800; i++ {
		match := slices.Contains(contract.SettlementWeekdays, int(candidate.Weekday()))
		if len(contract.SettlementMonthDays) > 0 {
			day, nextDay := candidate.Day(), candidate.AddDate(0, 0, 1).Day()
			if contract.MonthCalendar == "persian" {
				var ok bool
				day, ok = persianMonthDay(candidate)
				if !ok {
					return nil, fmt.Errorf("تاریخ خارج از دامنهٔ تقویم شمسی است")
				}
				nextDay, _ = persianMonthDay(candidate.AddDate(0, 0, 1))
			}
			match = slices.Contains(contract.SettlementMonthDays, day)
			if !match && nextDay == 1 && contract.MissingMonthDay == "last_day" {
				match = slices.ContainsFunc(contract.SettlementMonthDays, func(value int) bool { return value > day })
			}
		}
		if match && contract.HolidayPolicy == "next_working_day" {
			for j := 0; j < 400 && !working(candidate); j++ {
				candidate = candidate.AddDate(0, 0, 1)
			}
		}
		if match && working(candidate) {
			return &candidate, nil
		}
		candidate = candidate.AddDate(0, 0, 1)
	}
	return nil, fmt.Errorf("هیچ تاریخ تسویه‌ای با روزهای کاری سازگار نیست")
}

// The Jalali year break table determines the modern Iranian calendar's Nowruz.
func persianMonthDay(day time.Time) (int, bool) {
	year := day.Year() - 621
	start, ok := persianNewYear(year)
	if !ok {
		return 0, false
	}
	y, m, d := day.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if midnight.Before(start) {
		start, ok = persianNewYear(year - 1)
		if !ok {
			return 0, false
		}
	}
	offset := int(midnight.Sub(start) / (24 * time.Hour))
	if offset < 186 {
		return offset%31 + 1, true
	}
	return (offset-186)%30 + 1, true
}

func persianNewYear(year int) (time.Time, bool) {
	breaks := []int{-61, 9, 38, 199, 426, 686, 756, 818, 1111, 1181, 1210, 1635, 2060, 2097, 2192, 2262, 2324, 2394, 2456, 3178}
	if year < 1000 || year >= 3178 {
		return time.Time{}, false
	}
	gregorian := year + 621
	leapJ, previous, jump := -14, breaks[0], 0
	for _, next := range breaks[1:] {
		jump = next - previous
		if year < next {
			break
		}
		leapJ += jump/33*8 + jump%33/4
		previous = next
	}
	delta := year - previous
	leapJ += delta/33*8 + (delta%33+3)/4
	if jump%33 == 4 && jump-delta == 4 {
		leapJ++
	}
	leapG := gregorian/4 - (gregorian/100+1)*3/4 - 150
	return time.Date(gregorian, time.March, 20+leapJ-leapG, 0, 0, 0, 0, time.UTC), true
}

// FinancePersianDate converts a valid Solar Hijri civil date using the same calendar as settlement schedules.
func FinancePersianDate(year, month, day int) (time.Time, bool) {
	start, ok := persianNewYear(year)
	if !ok || month < 1 || month > 12 || day < 1 {
		return time.Time{}, false
	}
	days := 31
	offset := (month - 1) * 31
	if month >= 7 {
		offset, days = 186+(month-7)*30, 30
	}
	if month == 12 {
		next, ok := persianNewYear(year + 1)
		if !ok {
			return time.Time{}, false
		}
		days = int(next.Sub(start)/(24*time.Hour)) - offset
	}
	if day > days {
		return time.Time{}, false
	}
	return start.AddDate(0, 0, offset+day-1), true
}
