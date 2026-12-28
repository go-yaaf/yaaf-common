// Package utils provides a collection of utility functions, including helpers for time manipulation.
package utils

import (
	"strings"
	"time"

	"github.com/go-yaaf/yaaf-common/entity"
)

const maxPreallocSeries = 1 << 16

var timeFormatReplacer = strings.NewReplacer(
	"YYYY", "2006", "yyyy", "2006",
	"YY", "06", "yy", "06",
	"MMMM", "January", "MMM", "Jan", "MM", "01", "M", "1",
	"DDDD", "Monday", "dddd", "Monday",
	"DDD", "Mon", "ddd", "Mon",
	"DD", "02", "dd", "02",
	"D", "2", "d", "2",
	"HH", "15", "hh", "03",
	"H", "15", "h", "3",
	"mm", "04", "m", "4",
	"ss", "05", "s", "5",
	"TZD", "MST", "z", "MST",
	"Z", "-0700",
)

// TimeUtilsStruct provides a fluent interface for time-related operations.
// It encapsulates a base time and offers methods for formatting, manipulation, and time series generation.
type TimeUtilsStruct struct {
	baseTime entity.Timestamp
	SECOND   uint64
	MINUTE   uint64
	HOUR     uint64
	DAY      uint64
}

// TimeUtils is a factory function that creates a new TimeUtilsStruct with a given base time.
//
// Parameters:
//
//	ts: The base timestamp for time operations.
//
// Returns:
//
//	A new TimeUtilsStruct instance.
func TimeUtils(ts entity.Timestamp) *TimeUtilsStruct {
	return &TimeUtilsStruct{
		baseTime: ts,
		SECOND:   1000,
		MINUTE:   60 * 1000,
		HOUR:     60 * 60 * 1000,
		DAY:      24 * 60 * 60 * 1000,
	}
}

// Get returns the current base timestamp of the TimeUtilsStruct.
func (t *TimeUtilsStruct) Get() entity.Timestamp {
	return t.baseTime
}

// ConvertISO8601Format converts a date-time format string from ISO 8601 style to Go's reference time format.
// This allows for more intuitive format strings, such as "YYYY-MM-DD" instead of "2006-01-02".
func (t *TimeUtilsStruct) ConvertISO8601Format(format string) string {
	return timeFormatReplacer.Replace(format)
}

// Format converts the base timestamp to a formatted string.
// If no format is provided, it defaults to RFC3339.
func (t *TimeUtilsStruct) Format(format string) string {
	if format == "" {
		return t.baseTime.Time().Format(time.RFC3339)
	}
	layout := t.ConvertISO8601Format(format)
	return t.baseTime.Time().Format(layout)
}

// SetInterval executes a function at a specified interval.
// It can run the function synchronously or asynchronously.
// Returns a channel that can be used to stop the interval by sending a boolean value.
func (t *TimeUtilsStruct) SetInterval(someFunc func(), milliseconds int, async bool) chan bool {
	if milliseconds <= 0 {
		milliseconds = 1
	}
	interval := time.Duration(milliseconds) * time.Millisecond
	ticker := time.NewTicker(interval)
	clearChan := make(chan bool)

	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if async {
					go someFunc()
				} else {
					someFunc()
				}
			case <-clearChan:
				return
			}
		}
	}()
	return clearChan
}

// LowerBound rounds the base time down to the nearest specified duration.
func (t *TimeUtilsStruct) LowerBound(duration time.Duration) *TimeUtilsStruct {
	t.baseTime = entity.Timestamp(t.baseTime.Time().Truncate(duration).UnixMilli())
	return t
}

// UpperBound rounds the base time up to the nearest specified duration.
func (t *TimeUtilsStruct) UpperBound(duration time.Duration) *TimeUtilsStruct {
	bt := t.baseTime.Time()
	truncated := bt.Truncate(duration)
	if truncated.Equal(bt) {
		t.baseTime = entity.Timestamp(truncated.UnixMilli())
	} else {
		t.baseTime = entity.Timestamp(truncated.Add(duration).UnixMilli())
	}
	return t
}

func estimateSeriesCap(from, to time.Time, interval time.Duration) int {
	if interval <= 0 {
		return 0
	}
	diff := to.Sub(from)
	if diff < 0 {
		diff = -diff
	}
	est := int(diff/interval) + 1
	if est < 0 {
		return 0
	}
	if est > maxPreallocSeries {
		return maxPreallocSeries
	}
	return est
}

// GetSeries creates a slice of timestamps from the base time to a specified end time, at a given interval.
func (t *TimeUtilsStruct) GetSeries(end entity.Timestamp, interval time.Duration) []entity.Timestamp {
	if interval <= 0 {
		return nil
	}

	current := t.baseTime.Time()
	endTime := end.Time()
	series := make([]entity.Timestamp, 0, estimateSeriesCap(current, endTime, interval))

	if current.Before(endTime) {
		for !current.After(endTime) {
			series = append(series, entity.NewTimestamp(current))
			current = current.Add(interval)
		}
	} else {
		for !current.Before(endTime) {
			series = append(series, entity.NewTimestamp(current))
			current = current.Add(-interval)
		}
	}
	return series
}

// GetSeriesMap creates a map of timestamps from the base time to a specified end time, at a given interval.
// The map values are initialized to zero.
func (t *TimeUtilsStruct) GetSeriesMap(end entity.Timestamp, interval time.Duration) map[entity.Timestamp]int {
	if interval <= 0 {
		return make(map[entity.Timestamp]int)
	}

	timestamps := t.GetSeries(end, interval)
	series := make(map[entity.Timestamp]int, len(timestamps))
	for _, ts := range timestamps {
		series[ts] = 0
	}
	return series
}

// GetTimeFrames creates a slice of time frames from the base time to a specified end time, at a given interval.
func (t *TimeUtilsStruct) GetTimeFrames(end entity.Timestamp, interval time.Duration) []entity.TimeFrame {
	if interval <= 0 {
		return nil
	}

	timestamps := t.GetSeries(end, interval)
	if len(timestamps) <= 1 {
		return nil
	}
	series := make([]entity.TimeFrame, 0, len(timestamps)-1)
	for i := 0; i < len(timestamps)-1; i++ {
		series = append(series, entity.NewTimeFrame(timestamps[i], timestamps[i+1]))
	}
	return series
}

// GetTimeFramesMap creates a map of time frames from the base time to a specified end time, at a given interval.
func (t *TimeUtilsStruct) GetTimeFramesMap(end entity.Timestamp, interval time.Duration) map[entity.Timestamp]entity.TimeFrame {
	tfs := t.GetTimeFrames(end, interval)
	frames := make(map[entity.Timestamp]entity.TimeFrame, len(tfs))
	for _, tf := range tfs {
		frames[tf.From] = tf
	}
	return frames
}

// DayRange returns a TimeFrame representing the start and end of the day for the base time.
func (t *TimeUtilsStruct) DayRange() entity.TimeFrame {
	bt := t.baseTime.Time()
	year, month, day := bt.Date()
	startOfDay := time.Date(year, month, day, 0, 0, 0, 0, bt.Location())
	endOfDay := startOfDay.AddDate(0, 0, 1).Add(-time.Nanosecond)
	return entity.NewTimeFrame(entity.NewTimestamp(startOfDay), entity.NewTimestamp(endOfDay))
}

// MonthRange returns a TimeFrame representing the start and end of the month for the base time.
func (t *TimeUtilsStruct) MonthRange() entity.TimeFrame {
	bt := t.baseTime.Time()
	year, month, _ := bt.Date()
	startOfMonth := time.Date(year, month, 1, 0, 0, 0, 0, bt.Location())
	endOfMonth := startOfMonth.AddDate(0, 1, 0).Add(-time.Nanosecond)
	return entity.NewTimeFrame(entity.NewTimestamp(startOfMonth), entity.NewTimestamp(endOfMonth))
}

// CalculateInterval determines an appropriate time interval for a given time range.
// The interval is chosen based on the duration of the range (e.g., minutes for an hour, hours for a day).
func CalculateInterval(from, to entity.Timestamp) (rFrom, rTo entity.Timestamp, interval time.Duration) {
	delta := time.Duration(int64(to)-int64(from)) * time.Millisecond
	if delta < 0 {
		delta = -delta
	}

	switch {
	case delta <= time.Hour:
		interval = time.Minute
	case delta <= 2*24*time.Hour:
		interval = time.Hour
	case delta <= 30*24*time.Hour:
		interval = 24 * time.Hour
	case delta <= 60*24*time.Hour:
		interval = 7 * 24 * time.Hour
	default:
		interval = 30 * 24 * time.Hour
	}

	rFrom = entity.Timestamp(from.Time().Truncate(interval).UnixMilli())
	rTo = entity.Timestamp(to.Time().Truncate(interval).UnixMilli())
	return
}

// CreateTimeSeries creates a new TimeSeries entity with a given name, time range, and interval.
// The values of the time series are initialized with a provided initial value.
func CreateTimeSeries[T any](name string, from, to entity.Timestamp, interval time.Duration, initValue T) *entity.TimeSeries[T] {
	series := &entity.TimeSeries[T]{
		Name:   name,
		Range:  entity.NewTimeFrame(from, to),
		Values: make([]entity.TimeDataPoint[T], 0),
	}

	if interval <= 0 {
		return series
	}

	fromTime := from.Time()
	toTime := to.Time()
	current := fromTime.Truncate(interval)
	if fromTime.After(current) {
		current = current.Add(interval)
	}

	series.Values = make([]entity.TimeDataPoint[T], 0, estimateSeriesCap(current, toTime, interval))
	for !current.After(toTime) {
		series.Values = append(series.Values, entity.TimeDataPoint[T]{Timestamp: entity.NewTimestamp(current), Value: initValue})
		current = current.Add(interval)
	}
	return series
}

// HistogramTimeSeries converts a histogram (a map of timestamps to values) into a sorted and continuous TimeSeries.
func HistogramTimeSeries(name string, from, to entity.Timestamp, interval time.Duration, hist map[entity.Timestamp]entity.Tuple[int64, float64]) *entity.TimeSeries[float64] {
	timeSeries := CreateTimeSeries[float64](name, from, to, interval, 0.0)
	if len(hist) == 0 || len(timeSeries.Values) == 0 {
		return timeSeries
	}
	idxByTS := make(map[entity.Timestamp]int, len(timeSeries.Values))
	for i := range timeSeries.Values {
		idxByTS[timeSeries.Values[i].Timestamp] = i
	}
	for ts, val := range hist {
		if idx, ok := idxByTS[ts]; ok {
			timeSeries.Values[idx].Value = val.Value
		}
	}
	return timeSeries
}
