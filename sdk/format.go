package sdk

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // the zone database ships in the binary: Windows and minimal containers have none
)

// DateStyles lists the date styles a site can use, by the key stored in settings.
var DateStyles = []string{"dmy", "mdy", "ymd", "dmon"}

// NumberStyles lists the number styles a site can use, by the key stored in settings.
var NumberStyles = []string{"comma-dot", "dot-comma", "space-comma"}

var dateLayouts = map[string]string{"dmy": "02/01/2006", "mdy": "01/02/2006", "ymd": "2006-01-02", "dmon": "2 Jan 2006"}

// marks are the thousands and decimal separators of a number style.
type marks struct{ thousands, decimal string }

var numberMarks = map[string]marks{"comma-dot": {",", "."}, "dot-comma": {".", ","}, "space-comma": {" ", ","}}

// styles are the date and number styles of a language that has no settings of its own.
type styles struct{ date, number string }

var langDefaults = map[string]styles{"en": {"dmon", "comma-dot"}, "vi": {"dmy", "dot-comma"}}

// storedLayout is how the core and the plugins keep times in the database: UTC, as SQLite writes them.
const storedLayout = "2006-01-02 15:04:05"

// zones caches loaded time zones, so a page with many dates does not read the zone database every time.
var zones sync.Map

// Format is how a site writes dates and numbers. The core sends it to plugins with every request.
type Format struct {
	DateStyle   string // a key of DateStyles
	NumberStyle string // a key of NumberStyles
	Zone        string // an IANA time zone name; empty means UTC
}

// DefaultFormat is the format of a language that has no settings: its own styles, in UTC.
// A language without styles of its own uses English.
func DefaultFormat(lang string) Format {
	s, ok := langDefaults[lang]
	if !ok {
		s = langDefaults["en"]
	}
	return Format{DateStyle: s.date, NumberStyle: s.number, Zone: "UTC"}
}

// FormatOf reads the format the core sent with a request. A missing or unknown value falls back to DefaultFormat.
func FormatOf(r *http.Request) Format {
	f := DefaultFormat(Locale(r))
	if v := r.Header.Get(HeaderDate); slices.Contains(DateStyles, v) {
		f.DateStyle = v
	}
	if v := r.Header.Get(HeaderNumber); slices.Contains(NumberStyles, v) {
		f.NumberStyle = v
	}
	if v := r.Header.Get(HeaderTimezone); ValidZone(v) {
		f.Zone = v
	}
	return f
}

// ValidZone reports whether name is an IANA time zone. "Local" is refused because it depends on the server.
func ValidZone(name string) bool {
	if name == "" || name == "Local" {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

// Location returns the time zone of the format. An unknown name gives UTC.
func (f Format) Location() *time.Location {
	if z, ok := zones.Load(f.Zone); ok {
		return z.(*time.Location)
	}
	loc, err := time.LoadLocation(f.Zone)
	if err != nil || f.Zone == "Local" {
		loc = time.UTC
	}
	zones.Store(f.Zone, loc)
	return loc
}

// Date writes the day of t in the site time zone.
func (f Format) Date(t time.Time) string {
	return t.In(f.Location()).Format(f.layout())
}

// Time writes the day and the 24-hour clock of t in the site time zone.
func (f Format) Time(t time.Time) string {
	return t.In(f.Location()).Format(f.layout() + " 15:04")
}

// Stored writes a time kept as UTC text ("2006-01-02 15:04:05"). Any other text comes back unchanged.
func (f Format) Stored(s string) string {
	t, err := time.Parse(storedLayout, s)
	if err != nil {
		return s
	}
	return f.Time(t)
}

// Decimal writes v, an amount in minor units, with places decimal digits and the separators of the number style.
// For example 123456 with 2 places is "1,234.56" in comma-dot and "1.234,56" in dot-comma.
func (f Format) Decimal(v int64, places int) string {
	m, ok := numberMarks[f.NumberStyle]
	if !ok {
		m = numberMarks["comma-dot"]
	}
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	pow := int64(1)
	for range places {
		pow *= 10
	}
	whole := group(strconv.FormatInt(v/pow, 10), m.thousands)
	if places == 0 {
		return sign + whole
	}
	frac := strconv.FormatInt(v%pow, 10)
	return sign + whole + m.decimal + strings.Repeat("0", places-len(frac)) + frac
}

func (f Format) layout() string {
	if l, ok := dateLayouts[f.DateStyle]; ok {
		return l
	}
	return dateLayouts["dmon"]
}

// group puts sep between each group of three digits, counting from the right.
func group(digits, sep string) string {
	var b strings.Builder
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteString(sep)
		}
		b.WriteRune(r)
	}
	return b.String()
}
