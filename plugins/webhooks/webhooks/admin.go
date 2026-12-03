package webhooks

import (
	"bytes"
	"database/sql"
	"embed"
	"errors"
	"html/template"
	"maps"
	"net/http"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

//go:embed templates/*.html
var tplFS embed.FS

var tpl = template.Must(template.New("").Funcs(template.FuncMap{"t": T}).ParseFS(tplFS, "templates/*.html"))

// historyLimit is how many deliveries an address's page shows.
const historyLimit = 20

// endpointView is one address on the list page.
type endpointView struct {
	ID         int64
	URL        string
	EventNames []string
	Active     bool
	Added      string
}

// eventOption is one checkbox of the create form.
type eventOption struct {
	Name, Label string
	Checked     bool
}

// deliveryView is one row of an address's history.
type deliveryView struct {
	At, Event, Status, StatusLabel, Error, DeliveryID string
	Attempts, Code                                    int
}

// list shows the addresses and the form to add one.
func (s *Service) list(w http.ResponseWriter, r *http.Request) {
	s.renderList(w, r, http.StatusOK, nil)
}

// renderList writes the list page. extra holds what a form action adds: errors, the form's values, or the secret shown once.
func (s *Service) renderList(w http.ResponseWriter, r *http.Request, status int, extra map[string]any) {
	lang := sdk.Locale(r)
	eps, err := s.endpoints(r.Context())
	if err != nil {
		http.Error(w, "Could not read", http.StatusInternalServerError)
		return
	}
	format := sdk.FormatOf(r)
	views := make([]endpointView, 0, len(eps))
	for _, e := range eps {
		views = append(views, endpointView{ID: e.ID, URL: e.URL, EventNames: e.Events, Active: e.Active, Added: format.Stored(e.CreatedAt)})
	}
	checked, _ := extra["Checked"].(map[string]bool)
	var events []eventOption
	for _, ev := range Events {
		events = append(events, eventOption{Name: ev, Label: T(lang, "webhooks.event."+ev), Checked: checked[ev]})
	}
	data := map[string]any{"L": lang, "Title": T(lang, "webhooks.admin.title"), "Back": false,
		"Endpoints": views, "Events": events}
	maps.Copy(data, extra)
	render(w, status, "list", data)
}

// create adds an address and shows its secret once. The page is written directly, not redirected, so the secret is not kept
// in the URL or the history.
func (s *Service) create(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad form", http.StatusBadRequest)
		return
	}
	address := strings.TrimSpace(r.PostForm.Get("url"))
	checked := map[string]bool{}
	for _, ev := range r.PostForm["event"] {
		checked[ev] = true
	}
	var errs []string
	if err := checkURL(address); err != nil {
		errs = append(errs, err.Error())
	}
	events, err := parseEvents(r.PostForm["event"])
	if err != nil {
		errs = append(errs, err.Error())
	}
	if len(errs) > 0 {
		s.renderList(w, r, http.StatusUnprocessableEntity, map[string]any{"Errors": errs, "FormURL": address, "Checked": checked})
		return
	}
	secret, err := newSecret()
	if err != nil {
		http.Error(w, "Could not save", http.StatusInternalServerError)
		return
	}
	if _, err := s.addEndpoint(r.Context(), address, events, secret); err != nil {
		s.renderList(w, r, http.StatusInternalServerError, map[string]any{"Errors": []string{errSave.Error()}, "FormURL": address, "Checked": checked})
		return
	}
	s.renderList(w, r, http.StatusOK, map[string]any{"NewSecret": secret, "NewURL": address})
}

// details shows an address and its last deliveries.
func (s *Service) details(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	ep, err := s.endpoint(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "Could not read", http.StatusInternalServerError)
		return
	}
	rows, err := s.recentDeliveries(r.Context(), id, historyLimit)
	if err != nil {
		http.Error(w, "Could not read", http.StatusInternalServerError)
		return
	}
	lang := sdk.Locale(r)
	format := sdk.FormatOf(r)
	views := make([]deliveryView, 0, len(rows))
	for _, d := range rows {
		views = append(views, deliveryView{At: format.Stored(d.At), Event: d.Event, Status: d.Status,
			StatusLabel: T(lang, "webhooks.status."+d.Status), Error: d.Error, DeliveryID: d.DeliveryID,
			Attempts: d.Attempts, Code: d.Code})
	}
	render(w, http.StatusOK, "detail", map[string]any{"L": lang, "Title": ep.URL, "Back": true, "URL": ep.URL,
		"Active": ep.Active, "Added": format.Stored(ep.CreatedAt), "Rows": views})
}

// toggle turns an address on or off.
func (s *Service) toggle(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.toggleEndpoint(r.Context(), id); errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		http.Error(w, "Could not save", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/webhooks", http.StatusSeeOther)
}

// remove deletes an address and its history.
func (s *Service) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.removeEndpoint(r.Context(), id); errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		http.Error(w, "Could not save", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/webhooks", http.StatusSeeOther)
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

// render fills a template and writes it. The page may hold a secret, so it is never cached.
func render(w http.ResponseWriter, status int, name string, data map[string]any) {
	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, name, data); err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}
