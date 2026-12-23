# webkit

The look shared by [Akvarelo](https://github.com/akvarelo/akvarelo),
[Akvokluzo](https://github.com/akvarelo/akvokluzo) and the
[appliance](https://github.com/akvarelo/appliance): colours for light and
dark, header, settings layout, icons, logos and small JavaScript helpers.
Not related to the WebKit browser engine.

It is a Go module. The two files are embedded, so they are compiled into
the program that imports it; nothing is loaded at run time and each tool
picks its own version.

```go
import "github.com/akvarelo/webkit"

http.Handle("/", http.FileServerFS(webkit.With(pages))) // adds kit.css and kit.js
```

```html
<link rel="stylesheet" href="kit.css">
…
<header class="topbar" data-page="graph"></header>
<script src="kit.js"></script>
<script>Kit.header({ name: 'Akvarelo', logo: 'akvarelo', pages: [], health: 'api/health' });</script>
```

| Part | What it does |
| --- | --- |
| `Kit.header` | top bar: logo, pages, settings, light/dark, log out |
| `Kit.settings` | settings page: list of sections with search |
| `Kit.icon`, `Kit.iconBtn`, `data-icon="…"` | line icons |
| `Kit.logo` | logos of the three programs |
| `Kit.api`, `Kit.toast`, `Kit.showErr` | JSON calls, messages |
| `Kit.esc`, `Kit.num`, `Kit.bytes`, `Kit.ago` | text and numbers |

Behind the appliance, `Kit.settings` lists the sections of all programs on
every settings page; it reads them from the pages. The buttons for all apps
and logging out appear only when the health answer names their URLs.

The package `browsertest` opens the pages of a program in a headless
Chromium and checks what holds for all of them: no errors, no jumping back
while scrolling, nothing wider than the window, every icon button named.
Without a Chromium in `PATH` (or `$BROWSER`) such tests are skipped.

No framework, no build step, no dependencies.

**Changing it:** a tool started with `-web <its web folder>` serves a
`kit.css` or `kit.js` lying there instead of the embedded one. When it is
right, change it here, tag a version (`v0.2.0`) and run
`go get github.com/akvarelo/webkit@v0.2.0` in each tool.

Written with [Claude Code](https://claude.com/claude-code). [MIT](LICENSE).
