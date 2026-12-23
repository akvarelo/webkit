// Package browsertest opens a tool's pages in a headless Chromium and
// checks what every page has to do: load without errors, scroll without
// jumping back, fit the window, name its icon buttons.
//
// It speaks the DevTools protocol over a pipe and needs nothing but a
// Chromium or Chrome: the one in $BROWSER, else the first one in PATH.
// Without a browser the tests are skipped, unless $BROWSER is set.
package browsertest

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Browser is a running headless browser.
type Browser struct {
	in      io.Writer
	mu      sync.Mutex
	next    int
	waiting map[int]chan reply
	pages   map[string]*Page // by session
	closed  error
}

type reply struct {
	Result json.RawMessage
	Err    error
}

// Open starts a browser; it ends with the test.
func Open(t testing.TB) *Browser {
	t.Helper()
	path := os.Getenv("BROWSER")
	if path == "" {
		for _, name := range []string{"chromium", "chromium-browser", "google-chrome", "chrome"} {
			if p, err := exec.LookPath(name); err == nil {
				path = p
				break
			}
		}
	}
	if path == "" {
		t.Skip("no Chromium in PATH and $BROWSER not set")
	}
	toR, toW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	fromR, fromW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"--headless=new", "--remote-debugging-pipe", "--no-first-run", "--disable-gpu", "--disable-dev-shm-usage"}
	if dir := profileDir(t, path); dir != "" {
		args = append(args, "--user-data-dir="+dir)
	}
	if os.Geteuid() == 0 { // in a CI container
		args = append(args, "--no-sandbox")
	}
	cmd := exec.Command(path, append(args, "about:blank")...)
	cmd.ExtraFiles = []*os.File{toR, fromW} // the browser's fd 3 and 4
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	toR.Close()
	fromW.Close()
	b := &Browser{in: toW, waiting: map[int]chan reply{}, pages: map[string]*Page{}}
	go b.read(fromR)
	t.Cleanup(func() {
		_, _ = b.call("", "Browser.close", nil)
		toW.Close()
		done := make(chan struct{})
		go func() { _ = cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // only our process group
			<-done
		}
	})
	return b
}

// profileDir is a fresh profile. A Chromium from a snap sees neither /tmp
// nor hidden folders and brings its own temporary profile.
func profileDir(t testing.TB, path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil && (strings.HasPrefix(path, "/snap/") || strings.HasSuffix(real, "/snap")) {
		return ""
	}
	if b, err := os.ReadFile(path); err == nil && strings.Contains(string(b[:min(len(b), 4096)]), "/snap/bin") {
		return ""
	}
	return t.TempDir()
}

func (b *Browser) read(r io.Reader) {
	br := bufio.NewReaderSize(r, 1<<20)
	for {
		msg, err := br.ReadBytes(0)
		if err != nil {
			b.mu.Lock()
			b.closed = errors.New("browser ended")
			for id, ch := range b.waiting {
				ch <- reply{Err: b.closed}
				delete(b.waiting, id)
			}
			b.mu.Unlock()
			return
		}
		var m struct {
			ID        int
			SessionID string
			Method    string
			Params    json.RawMessage
			Result    json.RawMessage
			Error     *struct{ Message string }
		}
		if json.Unmarshal(msg[:len(msg)-1], &m) != nil {
			continue
		}
		b.mu.Lock()
		if ch := b.waiting[m.ID]; m.ID != 0 && ch != nil {
			delete(b.waiting, m.ID)
			rep := reply{Result: m.Result}
			if m.Error != nil {
				rep.Err = errors.New(m.Error.Message)
			}
			ch <- rep
		} else if p := b.pages[m.SessionID]; p != nil && m.Method != "" {
			p.event(m.Method, m.Params)
		}
		b.mu.Unlock()
	}
}

func (b *Browser) send(session, method string, params any) (chan reply, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed != nil {
		return nil, b.closed
	}
	b.next++
	msg := map[string]any{"id": b.next, "method": method}
	if params != nil {
		msg["params"] = params
	}
	if session != "" {
		msg["sessionId"] = session
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	ch := make(chan reply, 1)
	b.waiting[b.next] = ch
	_, err = b.in.Write(append(data, 0))
	return ch, err
}

func (b *Browser) call(session, method string, params any) (json.RawMessage, error) {
	ch, err := b.send(session, method, params)
	if err != nil {
		return nil, err
	}
	select {
	case r := <-ch:
		return r.Result, r.Err
	case <-time.After(20 * time.Second):
		return nil, fmt.Errorf("%s: no answer", method)
	}
}

// Page is one tab. Dialogs (confirm, prompt) are answered with OK and "test".
type Page struct {
	t       testing.TB
	b       *Browser
	session string

	mu   sync.Mutex
	errs []string
}

type args = map[string]any

// Page opens an empty tab of the given size.
func (b *Browser) Page(t testing.TB, width, height int) *Page {
	t.Helper()
	p := &Page{t: t, b: b}
	var target struct{ TargetID string }
	p.must(&target, "", "Target.createTarget", args{"url": "about:blank"})
	var att struct{ SessionID string }
	p.must(&att, "", "Target.attachToTarget", args{"targetId": target.TargetID, "flatten": true})
	p.session = att.SessionID
	b.mu.Lock()
	b.pages[p.session] = p
	b.mu.Unlock()
	for _, d := range []string{"Page", "Runtime", "Network"} {
		p.must(nil, p.session, d+".enable", nil)
	}
	p.must(nil, p.session, "Emulation.setDeviceMetricsOverride",
		args{"width": width, "height": height, "deviceScaleFactor": 1, "mobile": false})
	t.Cleanup(func() { _, _ = b.call("", "Target.closeTarget", args{"targetId": target.TargetID}) })
	return p
}

func (p *Page) must(out any, session, method string, params any) {
	p.t.Helper()
	res, err := p.b.call(session, method, params)
	if err == nil && out != nil {
		err = json.Unmarshal(res, out)
	}
	if err != nil {
		p.t.Fatalf("%s: %v", method, err)
	}
}

// event collects what a user would find in the browser's console. Called
// with the browser locked.
func (p *Page) event(method string, params json.RawMessage) {
	var e struct {
		Type             string
		ExceptionDetails struct {
			Text      string
			Exception struct{ Description string }
		}
		Args     []struct{ Value any }
		Response struct {
			Status int
			URL    string
		}
	}
	_ = json.Unmarshal(params, &e)
	msg := ""
	switch method {
	case "Page.javascriptDialogOpening": // say OK; the page waits for it
		go func() {
			_, _ = p.b.call(p.session, "Page.handleJavaScriptDialog", args{"accept": true, "promptText": "test"})
		}()
	case "Runtime.exceptionThrown":
		msg = "exception: " + e.ExceptionDetails.Text + " " + e.ExceptionDetails.Exception.Description
	case "Runtime.consoleAPICalled":
		if e.Type == "error" {
			msg = fmt.Sprint("console: ", e.Args)
		}
	case "Network.responseReceived":
		if e.Response.Status >= 400 {
			msg = fmt.Sprint(e.Response.Status, " ", e.Response.URL)
		}
	}
	if msg != "" {
		p.mu.Lock()
		p.errs = append(p.errs, msg)
		p.mu.Unlock()
	}
}

// Go opens url and waits until the page and its first requests are done.
func (p *Page) Go(url string) {
	p.t.Helper()
	p.must(nil, p.session, "Page.navigate", args{"url": "about:blank"}) // a new hash alone would not load
	p.must(nil, p.session, "Page.navigate", args{"url": url})
	p.Wait("location.href !== 'about:blank' && document.readyState === 'complete'")
	time.Sleep(400 * time.Millisecond)
}

// Eval runs JavaScript (promises are awaited) and stores its value in out,
// which may be nil.
func (p *Page) Eval(js string, out any) {
	p.t.Helper()
	var r struct {
		Result           struct{ Value json.RawMessage }
		ExceptionDetails *struct{ Exception struct{ Description string } }
	}
	p.must(&r, p.session, "Runtime.evaluate", args{"expression": js, "awaitPromise": true, "returnByValue": true, "userGesture": true})
	if r.ExceptionDetails != nil {
		p.t.Fatalf("%s: %s", js, r.ExceptionDetails.Exception.Description)
	}
	if out != nil && len(r.Result.Value) > 0 {
		if err := json.Unmarshal(r.Result.Value, out); err != nil {
			p.t.Fatalf("%s: %v", js, err)
		}
	}
}

// Wait waits until the JavaScript condition holds.
func (p *Page) Wait(cond string) {
	p.t.Helper()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		// between two pages the elements, or the page itself, may be missing
		var r struct{ Result struct{ Value bool } }
		res, err := p.b.call(p.session, "Runtime.evaluate", args{"expression": "(() => { try { return !!(" + cond + "); } catch { return false; } })()", "returnByValue": true})
		if err == nil && json.Unmarshal(res, &r) == nil && r.Result.Value {
			return
		}
		if time.Now().After(end) {
			p.t.Fatalf("still not true after 10 s: %s", cond)
		}
	}
}

// Click clicks the first element matching the selector with the mouse.
func (p *Page) Click(selector string) {
	p.t.Helper()
	sel, _ := json.Marshal(selector)
	p.Wait("document.querySelector(" + string(sel) + ")")
	var at struct{ X, Y float64 }
	p.Eval(`(() => { const e = document.querySelector(`+string(sel)+`); e.scrollIntoView({block: 'nearest'});
	  const r = e.getBoundingClientRect(); return {x: r.x + r.width / 2, y: r.y + r.height / 2}; })()`, &at)
	for _, typ := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
		p.mouse(typ, at.X, at.Y, args{"button": "left", "clickCount": 1})
	}
}

func (p *Page) mouse(typ string, x, y float64, more args) {
	p.t.Helper()
	a := args{"type": typ, "x": x, "y": y}
	for k, v := range more {
		a[k] = v
	}
	p.must(nil, p.session, "Input.dispatchMouseEvent", a)
}

// NoErrors reports exceptions, console errors and failed requests since
// the last call.
func (p *Page) NoErrors() {
	p.t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, e := range p.errs {
		p.t.Error(e)
	}
	p.errs = nil
}

// scrollerJS finds what the wheel scrolls in the middle of the window.
const scrollerJS = `(() => { let e = document.elementFromPoint(innerWidth / 2, innerHeight / 2);
  for (; e; e = e.parentElement) if (e.scrollHeight > e.clientHeight + 1 && /auto|scroll/.test(getComputedStyle(e).overflowY)) return e;
  return document.scrollingElement; })()`

// ScrollsDown turns the wheel over the page to its end; the page must
// never move back up by itself.
func (p *Page) ScrollsDown() {
	p.t.Helper()
	var size struct{ W, H float64 }
	p.Eval("({w: innerWidth, h: innerHeight})", &size)
	p.Eval("void (window.__scroller = "+scrollerJS+", window.__scroller.scrollTop = 0)", nil)
	last := 0.0
	for i := 0; i < 60; i++ {
		p.mouse("mouseWheel", size.W/2, size.H/2, args{"deltaX": 0, "deltaY": 160})
		time.Sleep(40 * time.Millisecond)
		p.mouse("mouseMoved", size.W/2+float64(i%5)*9, size.H/2, nil) // hover what came under the mouse
		var at struct {
			Top float64
			End bool
		}
		p.Eval("(() => { const e = window.__scroller; return {top: e.scrollTop, end: e.scrollTop + e.clientHeight >= e.scrollHeight - 2}; })()", &at)
		if at.Top < last-1 {
			p.t.Errorf("page jumped up from %.0f to %.0f while scrolling down", last, at.Top)
			return
		}
		last = at.Top
		if at.End {
			return
		}
	}
	p.t.Error("end of the page not reached")
}

// Looks checks the layout: nothing wider than the window, every button and
// link has a name.
func (p *Page) Looks() {
	p.t.Helper()
	var bad []string
	p.Eval(`(() => {
	  const bad = [];
	  if (document.documentElement.scrollWidth > innerWidth + 1) bad.push('page wider than the window: ' + document.documentElement.scrollWidth);
	  for (const e of document.querySelectorAll('button, a[href]')) {
	    if (!e.checkVisibility()) continue;
	    if (!(e.textContent.trim() || e.getAttribute('aria-label') || e.title)) bad.push('no name: ' + e.outerHTML.slice(0, 120));
	  }
	  return bad; })()`, &bad)
	for _, b := range bad {
		p.t.Error(b)
	}
}

// Theme switches to "light" or "dark".
func (p *Page) Theme(name string) {
	p.t.Helper()
	p.Eval("if ((document.documentElement.dataset.theme || (matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark')) !== '"+name+"') document.getElementById('btn-theme').click()", nil)
}

// Check runs the checks every page has to pass, for each path below base,
// in light and dark, in a large and a small window (side by side).
func Check(t *testing.T, b *Browser, base string, paths ...string) {
	t.Run("pages", func(t *testing.T) {
		for name, size := range map[string][2]int{"large": {1500, 900}, "small": {1024, 600}} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				p := b.Page(t, size[0], size[1])
				for _, path := range paths {
					for _, theme := range []string{"light", "dark"} {
						t.Run(theme+" "+strings.Trim(path, "/"), func(t *testing.T) {
							p.t = t
							p.Go(base + path)
							p.Theme(theme)
							p.Looks()
							p.ScrollsDown()
							p.NoErrors()
						})
						p.t = t
					}
				}
			})
		}
	})
}

// Start builds the program in the test's folder, runs it with args and
// waits until its address answers. It returns the base URL. "ADDR" in args
// is replaced by a free local address.
func Start(t testing.TB, args ...string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "program")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	for i := range args {
		args[i] = strings.ReplaceAll(args[i], "ADDR", addr)
	}
	var log strings.Builder
	cmd := exec.Command(bin, args...)
	cmd.Dir = t.TempDir()
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
		if t.Failed() {
			t.Logf("output of the program:\n%s", log.String())
		}
	})
	for i := 0; i < 100; i++ {
		if resp, err := http.Get("http://" + addr + "/"); err == nil {
			resp.Body.Close()
			return "http://" + addr
		}
		select {
		case <-done:
			t.Fatalf("program ended:\n%s", log.String())
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.Fatalf("no answer on %s", addr)
	return ""
}
