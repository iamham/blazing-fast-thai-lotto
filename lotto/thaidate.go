package lotto

import (
	"fmt"
	"regexp"
	"strconv"
	"time"

	// Embed tzdata so Asia/Bangkok resolves even on stripped serverless images.
	_ "time/tzdata"
)

var bangkok = mustLocation("Asia/Bangkok")

func mustLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

var thaiMonths = map[string]time.Month{
	"มกราคม":     time.January,
	"กุมภาพันธ์": time.February,
	"มีนาคม":     time.March,
	"เมษายน":     time.April,
	"พฤษภาคม":    time.May,
	"มิถุนายน":   time.June,
	"กรกฎาคม":    time.July,
	"สิงหาคม":    time.August,
	"กันยายน":    time.September,
	"ตุลาคม":     time.October,
	"พฤศจิกายน":  time.November,
	"ธันวาคม":    time.December,
}

var thaiMonthNames = [13]string{"", "มกราคม", "กุมภาพันธ์", "มีนาคม", "เมษายน", "พฤษภาคม", "มิถุนายน",
	"กรกฎาคม", "สิงหาคม", "กันยายน", "ตุลาคม", "พฤศจิกายน", "ธันวาคม"}

// thaiDateRe matches e.g. "งวดวันที่ 1 สิงหาคม 2569", "งวด 16 กรกฎาคม 2569" or a bare "1 สิงหาคม 2569".
var thaiDateRe = regexp.MustCompile(`(\d{1,2})\s+(\p{Thai}+)\s+(\d{4})`)

// ParseThaiDate extracts the first Thai-format date from s and returns it as a
// date in the Bangkok timezone. Years above 2400 are treated as Buddhist Era.
func ParseThaiDate(s string) (time.Time, error) {
	m := thaiDateRe.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, fmt.Errorf("no Thai date found in %q", s)
	}
	day, _ := strconv.Atoi(m[1])
	month, ok := thaiMonths[m[2]]
	if !ok {
		return time.Time{}, fmt.Errorf("unknown Thai month %q", m[2])
	}
	year, _ := strconv.Atoi(m[3])
	if year > 2400 {
		year -= 543
	}
	if year < 1900 || year > 3000 || day < 1 || day > 31 {
		return time.Time{}, fmt.Errorf("implausible date in %q", s)
	}
	return time.Date(year, month, day, 0, 0, 0, 0, bangkok), nil
}

// FormatThaiDate renders t as "งวดวันที่ D <month> <BE year>".
func FormatThaiDate(t time.Time) string {
	return fmt.Sprintf("งวดวันที่ %d %s %d", t.Day(), thaiMonthNames[t.Month()], t.Year()+543)
}

// BEDDMMYYYY renders t as DDMMYYYY with a Buddhist Era year, the format used
// by Sanook per-draw check page URLs (e.g. "01082569").
func BEDDMMYYYY(t time.Time) string {
	return fmt.Sprintf("%02d%02d%04d", t.Day(), int(t.Month()), t.Year()+543)
}
