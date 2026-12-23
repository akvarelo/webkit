package browsertest

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/akvarelo/webkit"
)

// The kit's own header and settings layout in a page of nothing else.
func TestKit(t *testing.T) {
	b := Open(t)
	page := `<!doctype html><title>kit</title><link rel="stylesheet" href="kit.css"><body>
<header class="topbar" data-page="settings"></header>
<script src="kit.js"></script><script>Kit.header({ name: 'Test', logo: 'akvarelo', settings: './', pages: [] });</script>
<div class="settings"><aside class="set-nav"></aside><main class="set-body">
<section class="set-section" id="one" data-title="One"><h2>One</h2><button class="icon-btn" data-icon="download" title="Get"></button></section>
<section class="set-section" id="two" data-title="Two"><h2>Two</h2><div style="height:3000px"></div></section>
</main></div><script>Kit.settings();</script>`
	mux := http.NewServeMux()
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.Handle("/", http.FileServerFS(webkit.With(fstest.MapFS{"index.html": {Data: []byte(page)}})))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	Check(t, b, srv.URL, "/#one", "/#two")

	p := b.Page(t, 1200, 800)
	p.Go(srv.URL + "/#one")
	p.Wait("document.querySelector('[data-icon] svg.icon path') && document.querySelector('.topbar svg.brand-mark circle')")
	p.Click(".set-nav a[href='#two'], .set-nav a[data-id=two]")
	p.Wait("document.getElementById('one').hidden && !document.getElementById('two').hidden")
	p.NoErrors()
}

// Behind the appliance every settings page lists the sections of all
// programs; on its own a tool shows only its own and no launcher.
func TestSettingsOfAll(t *testing.T) {
	b := Open(t)
	page := func(name, health string, sections ...string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprintf(w, `<!doctype html><title>x</title><link rel="stylesheet" href="/kit.css"><body>
<header class="topbar" data-page="settings"></header><script src="/kit.js"></script>
<script>Kit.header({ name: '%s', settings: './', pages: [], health: '%s' });</script>
<div class="settings"><aside class="set-nav"></aside><main class="set-body">`, name, health)
			for _, s := range sections {
				fmt.Fprintf(w, `<section class="set-section" id="%s" data-group="Own" data-title="%s">about %s</section>`, s, s, s)
			}
			io.WriteString(w, `</main></div><script>Kit.settings();</script>`)
		}
	}
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(webkit.With(fstest.MapFS{})))
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"version":"1","home":"/","logout":"/out"}`)
	})
	mux.HandleFunc("/alone/health", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, `{"version":"1","home":""}`) })
	mux.HandleFunc("/api/appliance/apps", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `[{"name":"One","settings":"/one/set.html"},{"name":"Off","settings":"/off/set.html"}]`)
	})
	mux.HandleFunc("/settings/", page("Appliance", "/health", "system", "backup"))
	mux.HandleFunc("/one/set.html", page("One", "/health", "networks", "devices"))
	mux.HandleFunc("/off/set.html", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	mux.HandleFunc("/alone/set.html", page("One", "/alone/health", "networks", "devices"))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	const list = "[...document.querySelectorAll('#set-links > :not([hidden])')].map((e) => e.textContent).join()"
	p := b.Page(t, 1200, 800)
	for _, path := range []string{"/settings/", "/one/set.html"} {
		p.Go(srv.URL + path)
		p.Wait(list + " === 'Appliance,system,backup,One,networks,devices'")
		p.Wait("!document.getElementById('btn-apps').hidden && !document.getElementById('btn-logout').hidden")
	}
	p.Click("#set-links a[href='/settings/#backup']")
	p.Wait("location.pathname === '/settings/' && document.querySelector('#backup').checkVisibility()")
	p.Eval("(() => { const s = document.getElementById('set-search'); s.value = 'about networks'; s.dispatchEvent(new Event('input')); })()", nil)
	p.Wait("[...document.querySelectorAll('#set-links a:not([hidden])')].map((e) => e.textContent).join() === 'networks'")

	p.Go(srv.URL + "/alone/set.html")
	p.Wait(list + " === 'Own,networks,devices'")
	p.Wait("document.getElementById('btn-apps').hidden && document.getElementById('btn-logout').hidden")
}
