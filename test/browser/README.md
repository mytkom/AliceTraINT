# Browser checks and frontend baseline

From the repository root on Linux, install Go as specified by `go.mod`, Node.js
22, PostgreSQL 16 server binaries and Cypress's Electron system libraries. Use
an unprivileged account with `initdb`, `pg_ctl`, and `createdb` on PATH or
discoverable through `pg_config`.

```sh
npm ci
npm run test:e2e
npm run test:e2e -- --spec cypress/e2e/training-datasets.cy.js
```

The launcher creates and removes a fresh PostgreSQL cluster under
`/tmp/alicetraint-browser.*`. PostgreSQL listens on a private Unix socket,
and the fixture app listens on a free loopback port. The app verifies the
cluster location before running migrations and seeds. It serves fixture
files from the same temporary root. The server uses the real Go handlers,
repositories, templates and HTMX, with local fakes for CERN SSO, JAliEn,
MonALISA and CCDB. No app `.env`, CERN credentials or GPU is needed.

For manual browser checks, `make run-test` starts the fixture app and
prints its URL. Stop it with Ctrl+C.

Cypress writes screenshots and videos under `artifacts/browser/`. Server
and PostgreSQL logs are under `artifacts/browser/e2e/`. GitHub Actions
uploads these on browser job failure.

## Performance baseline

Install Chrome and run the baseline separately from Cypress to avoid
competition for CPU. Set `CHROME_BIN` if Chrome has a different executable
name. The launcher runs three repetitions by default.

```sh
npm run test:baseline
BASELINE_REPETITIONS=1 CHROME_BIN=chromium npm run test:baseline
```

The JSON report is saved to `artifacts/browser/baseline/results.json`. It
covers the first two pages of 1,000-task and 1,000-dataset filtered lists,
the first two run pages of a 13,355-file dataset, two AOD directories,
a 6,000-file subset from the larger directory, and two tasks
with 180 and 738 plot URLs. The task list must render 25 rows with one
list request under 30 KB per page. The dataset list must render 25 rows
with one list request under 40 KB and fewer than 500 document elements.
Dataset details must render 50 run summaries with a document body under
55 KB and fewer than 400 elements. The file browser must render at most
50 rows per pane and fewer than 650 document elements. The initial search
or subset and the following single-file selection each make one request
with a body under 30 KB. List and detail frame proxies use two animation
frames after the rows appear.

The AOD metadata is generated in Go. Each plot URL serves a 640×480 synthetic PNG through the
real authenticated file route. The payload is the same for all plots.

Chrome runs headless at 1920×1080 over loopback with its HTTP cache disabled.
Directory navigation finishes before each timed action. The JAliEn fixture
returns prebuilt AOD metadata. The file browser pages through the search
snapshot kept in the draft. AOD payloads come from Resource Timing and
exclude HTTP headers. The report includes the number of elements in the
document and records each action's requests, each gallery's image responses,
and image elements. The AOD first-frame proxy is two animation frames
after the updated rows enter the DOM. For the atlas it is two frames after the first thumbnail
decodes. A file selection and a click on the next full-size image use the
same frame proxy. Gallery page load completion is recorded separately.

These timings are informational. Unmeasured cases include live CERN
latency, WAN or ingress behavior, warm gallery reloads, frame rate while
scrolling, or the cost of selecting files across directories.

### Recorded sample

2026-11-27. NixOS Linux on an AMD Ryzen 5 PRO 3500U with 21 GiB RAM, Chrome
156.0.8078.79, Node 22.14.0, Go 1.26.10, and PostgreSQL 16.4. Counts and
payloads were identical across three repetitions. Times are medians.
MB and KB use decimal units.

#### File browser with paging

Chrome 156.0.8078.79 over loopback. Counts and response sizes matched across
three repetitions. Times are median frame proxies.

| Dataset action | Available / selected totals | Rendered rows | Document elements | Initial response | Single-select response | First available / selected frame | Single select |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Find 10,581 files | 10,581 / 0 | 50 / 0 | 323 | 8,015 B | 8,170 B | 39 ms / — | 33 ms |
| Find 13,355 files | 13,355 / 0 | 50 / 0 | 323 | 8,116 B | 8,273 B | 30 ms / — | 33 ms |
| Select a 6,000-file subset | 7,355 / 6,000 | 50 / 50 | 523 | 16,010 B | 16,011 B | 41 ms / 41 ms | 33 ms |

#### File browser before paging

| Dataset action | Available / selected rows after action | Document elements | XHR count | XHR bodies | First available frame | First selected frame | Single select |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Find 10,581 files | 10,581 / 0 | 105,924 | 1 | 10.35 MB | 3.54 s | — | 401 ms |
| Find 13,355 files | 13,355 / 0 | 133,664 | 1 | 13.10 MB | 4.87 s | — | 443 ms |
| Select a 6,000-file subset | 7,355 / 6,000 | 133,664 | 2 | 5.87 + 13.10 MB | 7.52 s | 2.48 s | 309 ms |

#### Results atlas

Three cold Chrome repetitions per fixture. Each page requested 12 thumbnails, with
zero original requests before opening the viewer. Opening a card and advancing once
requested two originals and used one full-size image element. The runner gates fewer
than 45,000 HTML bytes, 220,000 thumbnail bytes and 450 document elements.

| Plots | Document elements | Cards | Thumbnail requests | Thumbnail bytes | HTML bytes | First thumbnail frame | Next full-size frame |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 180 | 211 | 12 | 12 | 184,272 | 14,656 | 123 ms | 23 ms |
| 738 | 211 | 12 | 12 | 184,272 | 14,684 | 115 ms | 28 ms |

#### Gallery before the atlas

| Plots | Document elements | Image elements | Image requests | Image bodies | HTML body | First plot frame | Page load | Next plot |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 180 | 1,009 | 360 | 180 | 4.25 MB | 137 KB | 200 ms | 530 ms | 33 ms |
| 738 | 3,799 | 1,476 | 738 | 17.43 MB | 532 KB | 458 ms | 2.17 s | 33 ms |
