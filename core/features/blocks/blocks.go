// Package blocks is the Block Engine. A page is a list of blocks. Each block is a small JSON object with a type and
// the values of that type's fields. Blocks render to HTML with every text escaped, to plain text for descriptions and
// search, and to Markdown for AI readers. Photos come from the media library through the Photos interface.
package blocks

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"
)

// MaxBlocks is the most blocks one page may hold.
const MaxBlocks = 100

// Block is one block as stored, e.g. {"type":"heading","level":"2","text":"Hello"}.
type Block map[string]any

// Field describes one input of a block type. The editor builds its form from this list.
type Field struct {
	Name     string
	Label    string // translation key
	Kind     string // text, textarea, select, image or url
	Required bool
	Max      int  // longest value in characters; 0 means no limit
	Filter   bool // the text is HTML: Clean keeps only what filter.go allows
	Options  []Option
}

// Option is one choice of a select field. Label is a translation key, or plain text for a photo.
type Option struct {
	Value    string
	Label    string
	Selected bool // set by Forms: the choice the block has now
}

// Type is a block type.
type Type struct {
	ID     string
	Label  string // translation key
	Fields []Field
}

// Raw is a block as the editor has it: every value is text, exactly as typed.
type Raw struct {
	Type   string
	Values map[string]string
}

// Photo is a picture from the media library, sized the way a block shows it.
type Photo struct {
	ID            int64
	URL           string // the copy a block shows: 800 px, or the main file when there is no smaller copy
	Thumb         string // a small copy for the editor
	Width, Height int    // size of URL
	Name          string // how the editor lists it
	WebP          string // the same copy as WebP, when there is one
}

// Photos is the part of the media library the blocks use.
type Photos interface {
	Photo(id int64) (Photo, bool) // false when the photo does not exist or was deleted
	List() []Photo                // the photos the editor can choose from
}

// Types lists the block types in the order the editor offers them.
var Types = []Type{
	{ID: "heading", Label: "block.heading", Fields: []Field{
		{Name: "level", Label: "block.level", Kind: "select", Required: true,
			Options: []Option{{Value: "2", Label: "2"}, {Value: "3", Label: "3"}, {Value: "4", Label: "4"}}},
		{Name: "text", Label: "block.text", Kind: "text", Required: true, Max: 200},
	}},
	{ID: "paragraph", Label: "block.paragraph", Fields: []Field{
		{Name: "text", Label: "block.text", Kind: "textarea", Required: true, Max: 5000},
	}},
	{ID: "image", Label: "block.image", Fields: []Field{
		{Name: "media", Label: "block.photo", Kind: "image", Required: true},
		{Name: "alt", Label: "block.alt", Kind: "text", Required: true, Max: 200},
		{Name: "caption", Label: "block.caption", Kind: "text", Max: 200},
	}},
	{ID: "list", Label: "block.list", Fields: []Field{
		{Name: "ordered", Label: "block.ordered", Kind: "select",
			Options: []Option{{Value: "no", Label: "block.no"}, {Value: "yes", Label: "block.yes"}}},
		{Name: "items", Label: "block.items", Kind: "textarea", Required: true, Max: 4000},
	}},
	{ID: "quote", Label: "block.quote", Fields: []Field{
		{Name: "text", Label: "block.text", Kind: "textarea", Required: true, Max: 1000},
		{Name: "cite", Label: "block.cite", Kind: "text", Max: 120},
	}},
	{ID: "columns", Label: "block.columns", Fields: []Field{
		{Name: "left", Label: "block.left", Kind: "textarea", Required: true, Max: 2000},
		{Name: "right", Label: "block.right", Kind: "textarea", Required: true, Max: 2000},
	}},
	{ID: "html", Label: "block.html", Fields: []Field{
		{Name: "html", Label: "block.html_text", Kind: "textarea", Required: true, Max: 8000, Filter: true},
	}},
	{ID: "button", Label: "block.button", Fields: []Field{
		{Name: "label", Label: "block.label", Kind: "text", Required: true, Max: 60},
		{Name: "url", Label: "block.link", Kind: "url", Required: true, Max: 500},
	}},
}

// Lookup returns a block type by id.
func Lookup(id string) (Type, bool) {
	for _, t := range Types {
		if t.ID == id {
			return t, true
		}
	}
	return Type{}, false
}

// New returns an empty block of a type, with each choice set to its first option.
func New(typeID string) (Raw, bool) {
	t, ok := Lookup(typeID)
	if !ok {
		return Raw{}, false
	}
	r := Raw{Type: t.ID, Values: map[string]string{}}
	for _, f := range t.Fields {
		if f.Kind == "select" {
			r.Values[f.Name] = f.Options[0].Value
		}
	}
	return r, true
}

// FromStored turns stored blocks into the editor's raw form. Blocks of a type this build does not know are dropped.
func FromStored(list []Block) []Raw {
	out := make([]Raw, 0, len(list))
	for _, b := range list {
		t, ok := Lookup(str(b, "type"))
		if !ok {
			continue
		}
		r := Raw{Type: t.ID, Values: map[string]string{}}
		for _, f := range t.Fields {
			r.Values[f.Name] = str(b, f.Name)
		}
		out = append(out, r)
	}
	return out
}

// FromForm reads the blocks the editor posted: b0_type and b0_text for the first block, b1_type for the second, and
// so on. Blocks of an unknown type are dropped.
func FromForm(form url.Values) []Raw {
	var out []Raw
	for i := 0; i < MaxBlocks; i++ {
		key := fmt.Sprintf("b%d_type", i)
		if _, ok := form[key]; !ok {
			break
		}
		t, ok := Lookup(form.Get(key))
		if !ok {
			continue
		}
		r := Raw{Type: t.ID, Values: map[string]string{}}
		for _, f := range t.Fields {
			r.Values[f.Name] = form.Get(fmt.Sprintf("b%d_%s", i, f.Name))
		}
		out = append(out, r)
	}
	return out
}

// Clean turns one raw block into a stored block. On a mistake it returns the translation key of the message.
func Clean(r Raw, photos Photos) (Block, string) {
	t, ok := Lookup(r.Type)
	if !ok {
		return nil, "pages.error.blocks"
	}
	b := Block{"type": t.ID}
	for _, f := range t.Fields {
		v := strings.TrimSpace(strings.ReplaceAll(r.Values[f.Name], "\r\n", "\n"))
		if v == "" {
			if f.Required {
				return nil, errorKey(f)
			}
			continue
		}
		if f.Max > 0 && len([]rune(v)) > f.Max {
			return nil, "pages.error.length"
		}
		if f.Filter {
			v = filterHTML(v)
		}
		switch f.Kind {
		case "select":
			if !hasOption(f.Options, v) {
				return nil, "pages.error.blocks"
			}
			b[f.Name] = v
		case "image":
			id := parseID(v)
			if _, ok := photos.Photo(id); !ok {
				return nil, "pages.error.photo"
			}
			b[f.Name] = id
		case "url":
			if !safeURL(v) {
				return nil, "pages.error.url"
			}
			b[f.Name] = v
		default:
			b[f.Name] = v
		}
	}
	return b, ""
}

// errorKey says what is wrong with an empty required field.
func errorKey(f Field) string {
	switch {
	case f.Kind == "image":
		return "pages.error.photo"
	case f.Kind == "url":
		return "pages.error.url"
	case f.Name == "alt":
		return "pages.error.alt"
	}
	return "pages.error.required"
}

func hasOption(opts []Option, v string) bool {
	for _, o := range opts {
		if o.Value == v {
			return true
		}
	}
	return false
}

// safeURL accepts web addresses and paths on this site. Anything else, such as javascript: or data:, is refused.
func safeURL(v string) bool {
	if strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "//") {
		return true
	}
	u, err := url.Parse(v)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

// Form is one block as the editor shows it.
type Form struct {
	Index  int // position in the page; the editor's buttons use it
	Number int // shown to the owner, from 1
	TypeID string
	Label  string
	Fields []FormField
}

// FormField is one input of a block in the editor. Input is the name the browser posts the value under.
type FormField struct {
	Input    string
	Label    string
	Kind     string
	Value    string
	Preview  string // thumbnail of the chosen photo
	Required bool
	Max      int
	Options  []Option
}

// Forms builds the editor's view of the blocks.
func Forms(list []Raw, photos Photos) []Form {
	var out []Form
	for i, r := range list {
		t, ok := Lookup(r.Type)
		if !ok {
			continue
		}
		f := Form{Index: i, Number: i + 1, TypeID: t.ID, Label: t.Label}
		for _, fd := range t.Fields {
			v := r.Values[fd.Name]
			ff := FormField{Input: fmt.Sprintf("b%d_%s", i, fd.Name), Label: fd.Label, Kind: fd.Kind, Value: v,
				Required: fd.Required, Max: fd.Max}
			switch fd.Kind {
			case "select":
				ff.Options = choices(fd.Options, v)
			case "image":
				ff.Options = photoChoices(photos, v)
				if p, ok := photos.Photo(parseID(v)); ok {
					ff.Preview = p.Thumb
				}
			}
			f.Fields = append(f.Fields, ff)
		}
		out = append(out, f)
	}
	return out
}

// choices marks the option the block has now.
func choices(opts []Option, value string) []Option {
	out := make([]Option, len(opts))
	for i, o := range opts {
		o.Selected = o.Value == value
		out[i] = o
	}
	return out
}

// photoChoices lists "no photo" and the library's photos. A photo the list leaves out (older than the newest ones)
// is still listed when the block uses it, so saving the page keeps it.
func photoChoices(photos Photos, value string) []Option {
	out := []Option{{Value: "", Label: "block.none", Selected: value == ""}}
	listed := false
	for _, p := range photos.List() {
		id := strconv.FormatInt(p.ID, 10)
		listed = listed || id == value
		out = append(out, Option{Value: id, Label: p.Name, Selected: id == value})
	}
	if listed || value == "" {
		return out
	}
	if p, ok := photos.Photo(parseID(value)); ok {
		out = append(out, Option{Value: value, Label: p.Name, Selected: true})
	}
	return out
}

// HTML renders blocks as page content. Text is escaped and links are checked. A photo the library no longer has
// is left out.
func HTML(list []Block, photos Photos) string {
	var b strings.Builder
	for _, blk := range list {
		switch str(blk, "type") {
		case "heading":
			lvl := clamp(num(blk, "level"), 2, 4)
			fmt.Fprintf(&b, "<h%d>%s</h%d>\n", lvl, esc(str(blk, "text")), lvl)
		case "paragraph":
			fmt.Fprintf(&b, "<p>%s</p>\n", lines(str(blk, "text")))
		case "image":
			p, ok := photos.Photo(num64(blk, "media"))
			if !ok {
				continue
			}
			if p.WebP != "" {
				fmt.Fprintf(&b, "<figure><picture><source type=\"image/webp\" srcset=\"%s\">", esc(p.WebP))
			} else {
				b.WriteString("<figure>")
			}
			fmt.Fprintf(&b, "<img src=\"%s\" alt=\"%s\" width=\"%d\" height=\"%d\" loading=\"lazy\">",
				esc(p.URL), esc(str(blk, "alt")), p.Width, p.Height)
			if p.WebP != "" {
				b.WriteString("</picture>")
			}
			if c := str(blk, "caption"); c != "" {
				fmt.Fprintf(&b, "<figcaption>%s</figcaption>", esc(c))
			}
			b.WriteString("</figure>\n")
		case "list":
			tag := "ul"
			if str(blk, "ordered") == "yes" {
				tag = "ol"
			}
			fmt.Fprintf(&b, "<%s>\n", tag)
			for _, item := range items(str(blk, "items")) {
				fmt.Fprintf(&b, "<li>%s</li>\n", esc(item))
			}
			fmt.Fprintf(&b, "</%s>\n", tag)
		case "quote":
			fmt.Fprintf(&b, "<blockquote><p>%s</p>", lines(str(blk, "text")))
			if c := str(blk, "cite"); c != "" {
				fmt.Fprintf(&b, "<footer>%s</footer>", esc(c))
			}
			b.WriteString("</blockquote>\n")
		case "button":
			if !safeURL(str(blk, "url")) {
				continue
			}
			fmt.Fprintf(&b, "<p><a class=\"button\" href=\"%s\">%s</a></p>\n", esc(str(blk, "url")), esc(str(blk, "label")))
		case "columns":
			fmt.Fprintf(&b, "<div class=\"cols\"><div><p>%s</p></div><div><p>%s</p></div></div>\n", lines(str(blk, "left")), lines(str(blk, "right")))
		case "html":
			b.WriteString(filterHTML(str(blk, "html")) + "\n")
		}
	}
	return b.String()
}

// Markdown renders blocks for AI readers: headings, text, photos with their caption, lists, quotes and links.
func Markdown(list []Block, photos Photos) string {
	var b strings.Builder
	for _, blk := range list {
		switch str(blk, "type") {
		case "heading":
			fmt.Fprintf(&b, "\n%s %s\n", strings.Repeat("#", clamp(num(blk, "level"), 2, 4)), str(blk, "text"))
		case "paragraph":
			fmt.Fprintf(&b, "\n%s\n", str(blk, "text"))
		case "image":
			if p, ok := photos.Photo(num64(blk, "media")); ok {
				fmt.Fprintf(&b, "\n![%s](%s)\n", str(blk, "alt"), p.URL)
				if c := str(blk, "caption"); c != "" {
					fmt.Fprintf(&b, "\n*%s*\n", c)
				}
			}
		case "list":
			for i, item := range items(str(blk, "items")) {
				if str(blk, "ordered") == "yes" {
					fmt.Fprintf(&b, "%d. %s\n", i+1, item)
				} else {
					fmt.Fprintf(&b, "- %s\n", item)
				}
			}
		case "quote":
			fmt.Fprintf(&b, "\n> %s\n", strings.ReplaceAll(str(blk, "text"), "\n", "\n> "))
			if c := str(blk, "cite"); c != "" {
				fmt.Fprintf(&b, "> — %s\n", c)
			}
		case "button":
			if safeURL(str(blk, "url")) {
				fmt.Fprintf(&b, "\n[%s](%s)\n", str(blk, "label"), str(blk, "url"))
			}
		case "columns":
			fmt.Fprintf(&b, "\n%s\n\n%s\n", str(blk, "left"), str(blk, "right"))
		case "html":
			fmt.Fprintf(&b, "\n%s\n", plainText(str(blk, "html")))
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}

// Text is the plain text of the blocks, for search and descriptions.
func Text(list []Block) string {
	var parts []string
	for _, blk := range list {
		switch str(blk, "type") {
		case "heading", "paragraph", "quote":
			parts = append(parts, str(blk, "text"))
		case "columns":
			parts = append(parts, str(blk, "left"), str(blk, "right"))
		case "html":
			parts = append(parts, plainText(str(blk, "html")))
		case "list":
			parts = append(parts, items(str(blk, "items"))...)
		case "button":
			parts = append(parts, str(blk, "label"))
		}
	}
	return strings.Join(parts, "\n")
}

// Description is the start of the text, for a search result or a share card. max is in characters.
func Description(list []Block, max int) string {
	text := strings.Join(strings.Fields(Text(list)), " ")
	if r := []rune(text); len(r) > max && max > 1 {
		return string(r[:max-1]) + "…"
	}
	return text
}

// PhotoIDs lists the photos the blocks show, so the library knows where each one is used.
func PhotoIDs(list []Block) []int64 {
	var ids []int64
	for _, blk := range list {
		if str(blk, "type") == "image" && num64(blk, "media") > 0 {
			ids = append(ids, num64(blk, "media"))
		}
	}
	return ids
}

// Parse reads the blocks stored as JSON.
func Parse(raw string) ([]Block, error) {
	var list []Block
	if raw == "" {
		return list, nil
	}
	err := json.Unmarshal([]byte(raw), &list)
	return list, err
}

// Encode stores blocks as JSON. An empty page is "[]", never "null".
func Encode(list []Block) string {
	if list == nil {
		list = []Block{}
	}
	b, _ := json.Marshal(list)
	return string(b)
}

// str reads a block value as text. Numbers, from JSON or from Go code, are written in full.
func str(b Block, key string) string {
	switch v := b[key].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(v, 10)
	case int:
		return strconv.Itoa(v)
	}
	return ""
}

func num64(b Block, key string) int64 {
	return parseID(str(b, key))
}

func num(b Block, key string) int {
	return int(num64(b, key))
}

// parseID reads a number such as a photo id. A value that is not a number gives 0, which no photo has.
func parseID(v string) int64 {
	id, _ := strconv.ParseInt(v, 10, 64)
	return id
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func esc(s string) string { return html.EscapeString(s) }

// lines escapes text and keeps its line breaks.
func lines(s string) string {
	return strings.ReplaceAll(esc(s), "\n", "<br>")
}

// items splits the text of a list block into its non-empty lines.
func items(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			out = append(out, t)
		}
	}
	return out
}
