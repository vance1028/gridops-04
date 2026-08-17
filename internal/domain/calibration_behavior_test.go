package domain

import (
	"testing"
	"time"
)

// day builds a date at midnight UTC.
func day(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// TestCalibrateOneMonthFromEveryMonthEnd is the point of this file.
//
// "One month later" is a calendar statement, not an arithmetic one. A certificate
// issued on the last day of a month is due on the last day of the next month, and
// a day number the target month does not have has to come back to that month's
// own last day. Letting it run past the end of the month hands the device extra
// days of validity precisely in the months where a schedule is easiest to get
// wrong.
func TestCalibrateOneMonthFromEveryMonthEnd(t *testing.T) {
	cases := []struct {
		last time.Time
		want time.Time
	}{
		{day(2026, time.January, 31), day(2026, time.February, 28)},
		{day(2028, time.January, 31), day(2028, time.February, 29)}, // leap year
		{day(2026, time.January, 30), day(2026, time.February, 28)},
		{day(2026, time.January, 29), day(2026, time.February, 28)},
		{day(2026, time.March, 31), day(2026, time.April, 30)},
		{day(2026, time.May, 31), day(2026, time.June, 30)},
		{day(2026, time.August, 31), day(2026, time.September, 30)},
		{day(2026, time.October, 31), day(2026, time.November, 30)},
		{day(2026, time.December, 31), day(2027, time.January, 31)},
	}
	for _, c := range cases {
		got := NextCalibrationDue(c.last, 1)
		if !got.Equal(c.want) {
			t.Errorf("%s 起算一个月得到 %s，想要 %s——月末校验的到期日必须落在下一个月里，不许溢出到再下个月",
				c.last.Format("2006-01-02"), got.Format("2006-01-02"), c.want.Format("2006-01-02"))
		}
	}
}

// TestCalibrateNeverLandsTwoMonthsOut states the same rule as an invariant: one
// month later is always inside the following month.
func TestCalibrateNeverLandsTwoMonthsOut(t *testing.T) {
	for _, last := range []time.Time{
		day(2026, time.January, 31), day(2026, time.January, 30), day(2026, time.January, 29),
		day(2026, time.March, 31), day(2026, time.May, 31), day(2026, time.August, 31),
		day(2026, time.October, 31), day(2027, time.January, 31),
	} {
		got := NextCalibrationDue(last, 1)
		wantMonth := last.AddDate(0, 0, -last.Day()+1).AddDate(0, 1, 0)
		if got.Year() != wantMonth.Year() || got.Month() != wantMonth.Month() {
			t.Errorf("%s 起算一个月落在了 %s，想要落在 %s 之内",
				last.Format("2006-01-02"), got.Format("2006-01"), wantMonth.Format("2006-01"))
		}
	}
}

// TestCalibrateOnAnOrdinaryDayIsUnchanged is the control: a day number the next
// month does have keeps that day number.
func TestCalibrateOnAnOrdinaryDayIsUnchanged(t *testing.T) {
	cases := []struct {
		last time.Time
		want time.Time
	}{
		{day(2026, time.January, 1), day(2026, time.February, 1)},
		{day(2026, time.January, 15), day(2026, time.February, 15)},
		{day(2026, time.January, 28), day(2026, time.February, 28)},
		{day(2026, time.July, 15), day(2026, time.August, 15)},
		{day(2026, time.November, 30), day(2026, time.December, 30)},
	}
	for _, c := range cases {
		if got := NextCalibrationDue(c.last, 1); !got.Equal(c.want) {
			t.Errorf("%s 起算一个月得到 %s，想要 %s",
				c.last.Format("2006-01-02"), got.Format("2006-01-02"), c.want.Format("2006-01-02"))
		}
	}
}

// TestCalibrateKeepsTheClockTime states that only the date moves.
func TestCalibrateKeepsTheClockTime(t *testing.T) {
	last := time.Date(2026, time.January, 31, 9, 30, 15, 0, time.UTC)
	got := NextCalibrationDue(last, 1)
	if got.Hour() != 9 || got.Minute() != 30 || got.Second() != 15 {
		t.Errorf("到期时刻是 %s，想要保持 09:30:15", got.Format("15:04:05"))
	}
	if got.Day() != 28 || got.Month() != time.February {
		t.Errorf("到期日是 %s，想要 2026-02-28", got.Format("2006-01-02"))
	}
}

// TestCalibrateOfNothing states the edges.
func TestCalibrateOfNothing(t *testing.T) {
	if got := NextCalibrationDue(time.Time{}, 1); !got.IsZero() {
		t.Errorf("没有校验记录时到期日应当也是零值，得到 %s", got)
	}
	if CalibrationOverdue(time.Time{}, day(2030, time.January, 1)) {
		t.Error("没有到期日的设备不该被判为超期")
	}
	due := day(2026, time.February, 28)
	if CalibrationOverdue(due, day(2026, time.February, 28)) {
		t.Error("到期当日不算超期")
	}
	if !CalibrationOverdue(due, day(2026, time.March, 1)) {
		t.Error("过了到期日就算超期")
	}
}
