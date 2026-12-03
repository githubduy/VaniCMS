package tests

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/cucumber/godog"

	"github.com/vanicms/vanicms/core/features/apitokens"
)

// apiEchoSource is a sample plugin for the API token scenarios. It answers with the scope and token headers the core
// set on the request, on /api/v1/echo (the API) and on /echo (an ordinary plugin page).
const apiEchoSource = `package main

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/vanicms/vanicms/sdk"
)

func echo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"scopes": r.Header.Get("X-Vani-Api-Scopes"),
		"token":  r.Header.Get("X-Vani-Api-Token"),
	})
}

func main() {
	p := sdk.New(sdk.Manifest{ID: "apiecho", Name: "API echo", Version: "1.0.0"})
	p.Handle("GET /api/v1/echo", echo)
	p.Handle("GET /echo", echo)
	if err := p.Run(); err != nil {
		log.Fatal(err)
	}
}
`

// tokenPattern finds a token on the page that shows a new one.
var tokenPattern = regexp.MustCompile(`vani_[A-Za-z0-9_-]{43}`)

// buildEchoPlugin compiles the echo module in dir into out. It runs outside the workspace, so GOWORK is off.
func buildEchoPlugin(out, dir string) error {
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	cmd := exec.Command("go", "build", "-o", out, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("build %s: %v\n%s", out, err, output)
	}
	return nil
}

// copyFile copies a built plugin from the shared test folder into the data folder of this scenario.
func copyFile(src, dst string, mode os.FileMode) error {
	body, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, body, mode)
}

// startWithAPISample starts VaniCMS with the shop plugin (setup needs a site type) and the API echo plugin. The echo
// plugin is its own small module that uses the sdk of this repository, so it is built here, in the data folder.
func (w *world) startWithAPISample() error {
	plugins := filepath.Join(w.dir, "api-plugins")
	if err := copyFile(filepath.Join(pluginsDir, "shop", "vani-shop"), filepath.Join(plugins, "shop", "vani-shop"), 0o755); err != nil {
		return err
	}
	src := filepath.Join(w.dir, "apiecho-src")
	sdkDir, err := filepath.Abs(filepath.Join("..", "..", "sdk"))
	if err != nil {
		return err
	}
	// The core module's checksums cover every dependency of the sdk, including the ones the sdk's own file leaves out.
	sum, err := os.ReadFile(filepath.Join(sdkDir, "..", "core", "go.sum"))
	if err != nil {
		return err
	}
	// The module file is the sdk's own, with the module name changed, so every indirect requirement is already listed.
	sdkMod, err := os.ReadFile(filepath.Join(sdkDir, "go.mod"))
	if err != nil {
		return err
	}
	gomod := strings.Replace(string(sdkMod), "module github.com/vanicms/vanicms/sdk", "module apiecho", 1) +
		"\nrequire github.com/vanicms/vanicms/sdk v0.0.0\n\nreplace github.com/vanicms/vanicms/sdk => " + sdkDir + "\n"
	for name, body := range map[string][]byte{"go.mod": []byte(gomod), "go.sum": sum, "main.go": []byte(apiEchoSource)} {
		if err := os.MkdirAll(src, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(src, name), body, 0o644); err != nil {
			return err
		}
	}
	if err := buildEchoPlugin(filepath.Join(plugins, "apiecho", "vani-apiecho"), src); err != nil {
		return err
	}
	w.plugins = plugins
	return w.startWith(plugins)
}

// apiToken returns the token the owner created under name. The owner sees each token once, so the test keeps it.
func (w *world) apiToken(name string) (string, error) {
	tok, ok := w.apiTokens[name]
	if !ok {
		return "", fmt.Errorf("no API token named %q was created", name)
	}
	return tok, nil
}

func (w *world) apiTokenID(name string) (int64, error) {
	var id int64
	err := w.app.DB.QueryRow(`SELECT id FROM api_tokens WHERE name = ? ORDER BY id DESC LIMIT 1`, name).Scan(&id)
	return id, err
}

func (w *world) ownerCreatesAPIToken(name, scopes string) error {
	form := url.Values{"name": {name}}
	for _, s := range strings.Split(scopes, ",") {
		if s != "" {
			form.Add("scope", s)
		}
	}
	if err := w.do(w.client, "POST", "/admin/api-tokens", form); err != nil {
		return err
	}
	if w.last.StatusCode == http.StatusOK {
		if tok := tokenPattern.FindString(w.body); tok != "" {
			if w.apiTokens == nil {
				w.apiTokens = map[string]string{}
			}
			w.apiTokens[name] = tok
		}
	}
	return nil
}

func (w *world) pageShowsAPIToken(name string) error {
	tok, err := w.apiToken(name)
	if err != nil {
		return err
	}
	if !strings.Contains(w.body, tok) {
		return fmt.Errorf("the page does not show the token")
	}
	return nil
}

func (w *world) ownerOpensAPITokenList() error {
	return w.visit("/admin/api-tokens")
}

func (w *world) listShowsNameNotToken(name string) error {
	tok, err := w.apiToken(name)
	if err != nil {
		return err
	}
	if !strings.Contains(w.body, name) {
		return fmt.Errorf("the list does not show %q", name)
	}
	if strings.Contains(w.body, tok) {
		return fmt.Errorf("the list shows the token again")
	}
	return nil
}

func (w *world) databaseKeepsHash(name string) error {
	tok, err := w.apiToken(name)
	if err != nil {
		return err
	}
	var byHash, byToken int
	if err := w.app.DB.QueryRow(`SELECT COUNT(*) FROM api_tokens WHERE token_hash = ?`, apitokens.Hash(tok)).Scan(&byHash); err != nil {
		return err
	}
	if err := w.app.DB.QueryRow(`SELECT COUNT(*) FROM api_tokens WHERE token_hash = ?`, tok).Scan(&byToken); err != nil {
		return err
	}
	if byHash != 1 || byToken != 0 {
		return fmt.Errorf("rows by hash %d, rows by raw token %d; want 1 and 0", byHash, byToken)
	}
	return nil
}

func (w *world) ownerRevokesAPIToken(name string) error {
	id, err := w.apiTokenID(name)
	if err != nil {
		return err
	}
	if err := w.do(w.client, "POST", "/admin/api-tokens/"+strconv.FormatInt(id, 10)+"/revoke", nil); err != nil {
		return err
	}
	return w.redirectedTo("/admin/api-tokens?revoked=1")
}

// keep stores a response as the last one, with its body read.
func (w *world) keep(res *http.Response) error {
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	w.last, w.body = res, string(b)
	return nil
}

// callAPI sends a GET to the API with the given headers and keeps the answer as the last response.
func (w *world) callAPI(path string, headers map[string]string) error {
	req, err := http.NewRequest(http.MethodGet, w.srv.URL+path, nil)
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := newClient().Do(req)
	if err != nil {
		return err
	}
	return w.keep(res)
}

func (w *world) clientCallsWithoutToken(path string) error {
	return w.callAPI(path, nil)
}

func (w *world) clientCallsWithToken(path, name string) error {
	tok, err := w.apiToken(name)
	if err != nil {
		return err
	}
	return w.callAPI(path, map[string]string{"Authorization": "Bearer " + tok})
}

func (w *world) clientCallsWithBearer(path, token string) error {
	return w.callAPI(path, map[string]string{"Authorization": "Bearer " + token})
}

func (w *world) clientCallsWithTokenAndHeader(path, name, header, value string) error {
	tok, err := w.apiToken(name)
	if err != nil {
		return err
	}
	return w.callAPI(path, map[string]string{"Authorization": "Bearer " + tok, header: value})
}

// ownerVisitsWithHeader loads a plugin page as the signed-in owner, with a header the visitor chose.
func (w *world) ownerVisitsWithHeader(path, header, value string) error {
	req, err := http.NewRequest(http.MethodGet, w.srv.URL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set(header, value)
	res, err := w.client.Do(req)
	if err != nil {
		return err
	}
	return w.keep(res)
}

func (w *world) responseIsJSONError(code string) error {
	if ct := w.last.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		return fmt.Errorf("content type %q, want JSON", ct)
	}
	want := fmt.Sprintf(`{"error":%q}`, code)
	if got := strings.TrimSpace(w.body); got != want {
		return fmt.Errorf("body %q, want %q", got, want)
	}
	return nil
}

// pluginSaw reads the echo plugin's answer from the last response.
func (w *world) pluginSaw() (scopes, token string, err error) {
	var got struct {
		Scopes string `json:"scopes"`
		Token  string `json:"token"`
	}
	if err := json.Unmarshal([]byte(w.body), &got); err != nil {
		return "", "", fmt.Errorf("the response is not the echo plugin's answer: %q", w.body)
	}
	return got.Scopes, got.Token, nil
}

func (w *world) pluginSawScopesAndToken(scopes, name string) error {
	gotScopes, gotToken, err := w.pluginSaw()
	if err != nil {
		return err
	}
	id, err := w.apiTokenID(name)
	if err != nil {
		return err
	}
	if gotScopes != scopes || gotToken != strconv.FormatInt(id, 10) {
		return fmt.Errorf("plugin saw scopes %q and token %q, want %q and %d", gotScopes, gotToken, scopes, id)
	}
	return nil
}

func (w *world) pluginSawNothing() error {
	gotScopes, gotToken, err := w.pluginSaw()
	if err != nil {
		return err
	}
	if gotScopes != "" || gotToken != "" {
		return fmt.Errorf("plugin saw scopes %q and token %q, want none", gotScopes, gotToken)
	}
	return nil
}

func (w *world) tokenHasBeenUsed(name string) error {
	id, err := w.apiTokenID(name)
	if err != nil {
		return err
	}
	var n int
	if err := w.app.DB.QueryRow(`SELECT COUNT(*) FROM api_tokens WHERE id = ? AND last_used_at IS NOT NULL`, id).Scan(&n); err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("last_used_at is not set")
	}
	return nil
}

func registerAPITokens(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^VaniCMS starts with the API sample plugin$`, w.startWithAPISample)
	sc.Step(`^the owner creates the API token "([^"]*)" with the scopes "([^"]*)"$`, w.ownerCreatesAPIToken)
	sc.Step(`^the page shows the API token "([^"]*)"$`, w.pageShowsAPIToken)
	sc.Step(`^the owner opens the API token list$`, w.ownerOpensAPITokenList)
	sc.Step(`^the API token list shows "([^"]*)" but not its token$`, w.listShowsNameNotToken)
	sc.Step(`^the database keeps only the hash of the API token "([^"]*)"$`, w.databaseKeepsHash)
	sc.Step(`^the owner revokes the API token "([^"]*)"$`, w.ownerRevokesAPIToken)
	sc.Step(`^a client calls GET "([^"]*)" without a token$`, w.clientCallsWithoutToken)
	sc.Step(`^a client calls GET "([^"]*)" with the API token "([^"]*)"$`, w.clientCallsWithToken)
	sc.Step(`^a client calls GET "([^"]*)" with the bearer token "([^"]*)"$`, w.clientCallsWithBearer)
	sc.Step(`^a client calls GET "([^"]*)" with the API token "([^"]*)" and the header "([^"]*)" set to "([^"]*)"$`, w.clientCallsWithTokenAndHeader)
	sc.Step(`^the owner visits "([^"]*)" with the header "([^"]*)" set to "([^"]*)"$`, w.ownerVisitsWithHeader)
	sc.Step(`^the response is a JSON error "([^"]*)"$`, w.responseIsJSONError)
	sc.Step(`^the plugin saw scopes "([^"]*)" and the token id of the API token "([^"]*)"$`, w.pluginSawScopesAndToken)
	sc.Step(`^the plugin saw no scopes and no token id$`, w.pluginSawNothing)
	sc.Step(`^the API token "([^"]*)" has been used$`, w.tokenHasBeenUsed)
}
