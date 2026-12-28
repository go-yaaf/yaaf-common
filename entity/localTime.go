package entity

import (
	"strconv"
	"strings"
	"time"
)

var iso8601Replacer = strings.NewReplacer(
	"YYYY", "2006", "yyyy", "2006",
	"YY", "06", "yy", "06",
	"MMMM", "January", "MMM", "Jan", "MM", "01", "M", "1",
	"dddd", "Monday", "DDDD", "Monday",
	"ddd", "Mon", "DDD", "Mon",
	"dd", "02", "DD", "02",
	"d", "2", "D", "2",
	"HH", "15", "hh", "15", "H", "3", "h", "3",
	"mm", "04", "m", "4",
	"ss", "05", "s", "5",
	"TZD", "MST", "z", "MST", "Z", "-0700",
	"a", "PM", "A", "PM",
)

// region LocalTimes ----------------------------------------------------------------------------------------------------

// LocalTime represents the time (year, month, day, hour, minute, second) as number in the following format: YYYYMMDDhhmmss.
// It is useful for storing time in a compact, human-readable integer format that preserves sorting order.
// @Data
// @ResourceGroup: Base
type LocalTime int64

// LocalTimestamp converts one or more LocalTime values to a Timestamp.
// If arguments are provided, it converts the first LocalTime to Timestamp.
// If no arguments are provided, it returns the current time as a Timestamp derived from LocalTime format.
func LocalTimestamp(lt ...LocalTime) Timestamp {
	if len(lt) > 0 {
		return Timestamp(lt[0])
	}
	return Timestamp(FromTime(time.Now()))
}

// FromTime converts a standard Go time.Time object to LocalTime.
// The time is converted to UTC before being formatted as YYYYMMDDhhmmss.
func FromTime(t time.Time) LocalTime {
	utc := t.UTC()
	result := utc.Year() * 10000000000
	result += int(utc.Month()) * 100000000
	result += utc.Day() * 1000000
	result += utc.Hour() * 10000
	result += utc.Minute() * 100
	result += utc.Second()

	return LocalTime(result)
}

// FromTimestamp converts a Timestamp to LocalTime.
func FromTimestamp(ts Timestamp) LocalTime {
	return FromTime(ts.Time())
}

// LocalNow returns the current UTC time as a LocalTime (YYYYMMDDhhmmss).
func LocalNow() LocalTime {
	return FromTime(time.Now())
}

// Add adds a duration to the LocalTime and returns a new LocalTime using UTC calendar arithmetic.
func (lt *LocalTime) Add(delta time.Duration) LocalTime {
	return FromTime(lt.Time().Add(delta))
}

// Time converts LocalTime to a standard Go time.Time object in UTC.
func (lt *LocalTime) Time() (result time.Time) {
	year, month, day, hours, minutes, seconds := lt.Split()
	return time.Date(year, time.Month(month), day, hours, minutes, seconds, 0, time.UTC)
}

// Split parses the LocalTime integer into its components: year, month, day, hour, minute, second.
func (lt *LocalTime) Split() (year, month, day, hours, minutes, seconds int) {

	str := strconv.FormatInt(int64(*lt), 10)
	if len(str) >= 4 {
		year, _ = strconv.Atoi(str[:4])
	}
	if len(str) >= 6 {
		month, _ = strconv.Atoi(str[4:6])
	}
	if len(str) >= 8 {
		day, _ = strconv.Atoi(str[6:8])
	}
	if len(str) >= 10 {
		hours, _ = strconv.Atoi(str[8:10])
	}
	if len(str) >= 12 {
		minutes, _ = strconv.Atoi(str[10:12])
	}
	if len(str) >= 14 {
		seconds, _ = strconv.Atoi(str[12:14])
	}
	return
}

// String converts LocalTime to a formatted string.
// It supports custom formatting patterns similar to other time libraries.
func (lt *LocalTime) String(format string) string {
	layout := ConvertISO8601Format(format)
	return lt.Time().Format(layout)
}

// ConvertISO8601Format converts a custom date format string (e.g., "YYYY-MM-DD") to Go's reference time format.
// This helper function allows using more familiar format strings instead of Go's specific reference date (Mon Jan 2 15:04:05 MST 2006).
func ConvertISO8601Format(format string) string {
	if len(format) == 0 {
		return "2006-01-02 15:04:05"
	}
	return iso8601Replacer.Replace(format)
}

// Timestamp converts LocalTime to a Timestamp (Epoch milliseconds).
func (lt *LocalTime) Timestamp() Timestamp {
	return Timestamp(*lt)
}

// endregion
