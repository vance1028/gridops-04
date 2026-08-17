package domain

import "time"

// CalibrationIntervalMonths is how long a calibration certificate is valid for
// the field devices in this microgrid: one month for battery cabins and
// converters, counted from the day the calibration was carried out.
const CalibrationIntervalMonths = 1

// NextCalibrationDue returns the day the next calibration falls due, counting
// whole months from last.
//
// Counting a month is not the same as adding thirty days, and it is not the same
// as letting a day number spill into the following month either: a device
// calibrated on the 31st of January is due on the last day of February, not on
// the 2nd or 3rd of March. A calendar month that is shorter than the day number
// clamps to its own last day, which is what every calibration schedule in the
// field means by "one month later". Add the months and let the day number spill
// over and the certificate silently gains two or three days of validity in
// exactly the months where a device is most likely to be missed.
func NextCalibrationDue(last time.Time, months int) time.Time {
	if last.IsZero() {
		return time.Time{}
	}
	y, m, d := last.Date()
	target := time.Date(y, m, 1, last.Hour(), last.Minute(), last.Second(), last.Nanosecond(), last.Location())
	target = target.AddDate(0, months, 0)
	if last := daysInMonth(target.Year(), target.Month()); d > last {
		d = last
	}
	return time.Date(target.Year(), target.Month(), d,
		target.Hour(), target.Minute(), target.Second(), target.Nanosecond(), target.Location())
}

// daysInMonth returns how many days the given month holds.
func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, -1).Day()
}

// CalibrationOverdue reports whether a device whose calibration fell due at due
// is past it at now. A zero due date means no calibration has ever been
// recorded, which is not the same as being overdue.
func CalibrationOverdue(due, now time.Time) bool {
	if due.IsZero() {
		return false
	}
	return now.After(due)
}
