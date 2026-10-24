package tests

import (
	"fmt"
	"net/url"

	"github.com/cucumber/godog"
)

func (w *world) userID(email string) (int64, error) {
	var id int64
	err := w.app.DB.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(&id)
	return id, err
}

func (w *world) addUser(name, email, role, pw string) error {
	form := url.Values{"name": {name}, "email": {email}, "role": {role}, "password": {pw}}
	if err := w.do(w.client, "POST", "/admin/users", form); err != nil {
		return err
	}
	return w.redirectedTo("/admin/users?saved=1")
}

func (w *world) editorTriesToAddUser(name, email, role, pw string) error {
	if w.other == nil {
		return fmt.Errorf("the editor has not signed in")
	}
	form := url.Values{"name": {name}, "email": {email}, "role": {role}, "password": {pw}}
	return w.do(w.other, "POST", "/admin/users", form)
}

func (w *world) editorSignsIn(email, pw string) error {
	w.other = newClient()
	if err := w.login(w.other, email, pw); err != nil {
		return err
	}
	return w.redirectedTo("/admin")
}

func (w *world) editorOpens(path string, code int) error {
	if w.other == nil {
		return fmt.Errorf("the editor has not signed in")
	}
	if err := w.do(w.other, "GET", path, nil); err != nil {
		return err
	}
	return w.status(code)
}

func (w *world) visitorSignsIn(email, pw string, code int) error {
	if err := w.login(newClient(), email, pw); err != nil {
		return err
	}
	return w.status(code)
}

func (w *world) ownerDisables(email string) error {
	id, err := w.userID(email)
	if err != nil {
		return err
	}
	if err := w.do(w.client, "POST", fmt.Sprintf("/admin/users/%d/disabled", id), url.Values{"disabled": {"1"}}); err != nil {
		return err
	}
	return w.redirectedTo("/admin/users?saved=1")
}

func (w *world) ownerTriesToDisable(email string) error {
	id, err := w.userID(email)
	if err != nil {
		return err
	}
	return w.do(w.client, "POST", fmt.Sprintf("/admin/users/%d/disabled", id), url.Values{"disabled": {"1"}})
}

func registerUsers(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner adds the user "([^"]*)" with email "([^"]*)" and role "([^"]*)" and password "([^"]*)"$`, w.addUser)
	sc.Step(`^the editor tries to add a user "([^"]*)" with email "([^"]*)" and role "([^"]*)" and password "([^"]*)"$`, w.editorTriesToAddUser)
	sc.Step(`^the editor logs in with "([^"]*)" and "([^"]*)"$`, w.editorSignsIn)
	sc.Step(`^the editor opens "([^"]*)" and gets (\d+)$`, w.editorOpens)
	sc.Step(`^a visitor logs in as "([^"]*)" with "([^"]*)" and gets (\d+)$`, w.visitorSignsIn)
	sc.Step(`^the owner disables the user "([^"]*)"$`, w.ownerDisables)
	sc.Step(`^the owner tries to disable the user "([^"]*)"$`, w.ownerTriesToDisable)
}
