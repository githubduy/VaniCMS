package tests

import (
	"fmt"
	"net/http"
	"net/url"
	"sync"

	"github.com/cucumber/godog"
)

// ownerChangesRole sets the role of a user. The server saves the list and redirects to it.
func (w *world) ownerChangesRole(email, role string) error {
	id, err := w.userID(email)
	if err != nil {
		return err
	}
	if err := w.do(w.client, "POST", fmt.Sprintf("/admin/users/%d/role", id), url.Values{"role": {role}}); err != nil {
		return err
	}
	return w.redirectedTo("/admin/users?saved=1")
}

// ownerTriesToChangeRole sends a role change that the server should refuse.
func (w *world) ownerTriesToChangeRole(email, role string) error {
	id, err := w.userID(email)
	if err != nil {
		return err
	}
	return w.do(w.client, "POST", fmt.Sprintf("/admin/users/%d/role", id), url.Values{"role": {role}})
}

// ownerLogsOut signs the owner out, which sends them to the sign-in page.
func (w *world) ownerLogsOut() error {
	if err := w.do(w.client, "POST", "/logout", nil); err != nil {
		return err
	}
	return w.redirectedTo("/login")
}

// secondAdminSignsIn signs in a second administrator. Their browser is kept in w.other.
func (w *world) secondAdminSignsIn(email, pw string) error {
	w.other = newClient()
	if err := w.login(w.other, email, pw); err != nil {
		return err
	}
	return w.redirectedTo("/admin")
}

// demoteToEditor sends a role change to "editor" from the given browser. It does not touch the last response, so two
// of these can run at the same moment.
func (w *world) demoteToEditor(c *http.Client, id int64, token string) {
	res, err := c.PostForm(fmt.Sprintf("%s/admin/users/%d/role", w.srv.URL, id), url.Values{"role": {"editor"}, "csrf": {token}})
	if err == nil {
		res.Body.Close()
	}
}

// adminsDemoteEachOther makes the two administrators demote each other at the same moment, many times. Every round
// starts with both of them active again. After each round at least one administrator must still be active.
func (w *world) adminsDemoteEachOther(rounds int) error {
	owner, err := w.userID("owner@example.com")
	if err != nil {
		return err
	}
	second, err := w.userID("second@example.com")
	if err != nil {
		return err
	}
	for i := 1; i <= rounds; i++ {
		if _, err := w.app.DB.Exec(`UPDATE users SET role = 'admin', disabled = 0 WHERE id IN (?, ?)`, owner, second); err != nil {
			return err
		}
		ownerToken, err := w.csrf(w.client)
		if err != nil {
			return err
		}
		secondToken, err := w.csrf(w.other)
		if err != nil {
			return err
		}
		// Both requests wait for the same signal, so they start at (almost) the same moment.
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			w.demoteToEditor(w.client, second, ownerToken)
		}()
		go func() {
			defer wg.Done()
			<-start
			w.demoteToEditor(w.other, owner, secondToken)
		}()
		close(start)
		wg.Wait()
		var active int
		if err := w.app.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin' AND disabled = 0`).Scan(&active); err != nil {
			return err
		}
		if active == 0 {
			return fmt.Errorf("round %d: no active administrator is left", i)
		}
	}
	return nil
}

func registerUsersRoles(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner changes the role of "([^"]*)" to "([^"]*)"$`, w.ownerChangesRole)
	sc.Step(`^the owner tries to change the role of "([^"]*)" to "([^"]*)"$`, w.ownerTriesToChangeRole)
	sc.Step(`^the owner logs out$`, w.ownerLogsOut)
	sc.Step(`^a second administrator logs in with "([^"]*)" and "([^"]*)"$`, w.secondAdminSignsIn)
	sc.Step(`^the two administrators demote each other (\d+) times at the same moment$`, w.adminsDemoteEachOther)
}
