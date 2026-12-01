# Architecture

AliceTraINT has two programs: the [web app](https://github.com/mytkom/AliceTraINT), which users log in to, and the [training module](https://github.com/mytkom/AliceTraINT_pidml_training_module), which runs on training machines and does the training. Everything else is an external service at CERN that one of the two calls.

Today there is one kind of training module, for PIDML. The web app could later serve more kinds, including modules for other projects. That needs changes to the current design, because the web app has a single configuration form and one shared queue from which any training machine takes any task. Each kind of module would need its own configuration, and the queue would need to give a machine only the tasks its module can run. Both changes are feasible within the current architecture.

## The parts

The web app is the only part that users and training modules talk to. Training modules always start the conversation: they poll the web app for work, so a training machine needs outbound network access only and the web app never connects to it.

```mermaid
flowchart TB
  accTitle: System architecture
  accDescr: The browser and the training modules call the web app. The web app stores data in PostgreSQL and result files on EOS, and calls CERN SSO, the GRID through JAliEn, MonALISA and CCDB. Training modules download AOD files from the GRID and keep prepared datasets as files in a dataset cache directory on the training machine.

  browser([Browser])
  subgraph machine[Training machine]
    module[Training module] -->|prepared datasets| cache@{ shape: docs, label: "Dataset cache directory" }
  end
  web["Web app<br>(container on CERN PaaS)"]
  subgraph services[CERN services]
    sso[CERN SSO]
    monalisa[MonALISA]
    ccdb[CCDB]
    grid[(GRID)]
  end
  subgraph storage[Storage]
    db[(PostgreSQL on DBoD)]
    eos[(Results storage on EOS)]
  end

  browser -->|pages| web
  module -->|poll, status, results| web
  module -->|download AODs| grid
  web -->|token check| sso
  web -->|run lists| monalisa
  web -->|run times, ONNX upload| ccdb
  web -->|browse, find AODs| grid
  web -->|data| db
  web -->|result files| eos
```

The web app runs as one container on CERN PaaS (OpenShift). It keeps its data in a PostgreSQL database on CERN DB-on-Demand and stores the files that training tasks upload (logs, plots, ONNX models) in a directory on EOS.

Each training machine runs a training module with its own dataset cache, which is a directory on the machine's disk rather than a database. Before a task can train, the module prepares its dataset: it downloads the AOD files from the GRID in batches of up to 10, runs the [PIDML producer](https://github.com/AliceO2Group/O2Physics/blob/master/Tools/PIDML/pidMlProducer.cxx) (`o2-analysis-pid-ml-producer` in O2Physics) on each batch and subsamples the output into one ROOT file. This is slow, so the module keeps the file in the cache as `<checksum>.root`, with a `<checksum>.meta.json` next to it. The checksum is a SHA-256 of the sorted AOD file paths, `IsONe`, `IsData` and the subsample event count, so a later task with the same dataset and settings finds the file and skips straight to training.

The cache directory is set by `ALICETRAINT_DATASET_CACHE_DIR_PATH` in the training module. With Docker it is mounted as a volume, so it survives a new container. The module never deletes cached files. If you delete one, the next task on that dataset prepares it again.

| Service | Used for | Protocol |
|---|---|---|
| CERN SSO | Logging users in | OpenID Connect over HTTPS |
| JAliEn | Browsing GRID directories and finding AOD files for a training dataset | WebSocket over TLS, authenticated with the GRID certificate |
| MonALISA | Run lists of productions, anchored productions and period descriptions | HTTPS, authenticated with the GRID certificate |
| CCDB | Start and end times of runs, and uploading ONNX models | HTTPS, authenticated with the GRID certificate |
| GRID storage | Downloading AOD files (training module only) | `alien_cp` |

The web app uses its GRID certificate for JAliEn, MonALISA and CCDB, and does not start without one.

## Inside the web app

The web app is a Go program that renders HTML on the server. Pages are Go templates, and [HTMX](https://htmx.org/docs/) (version 1.9.12, loaded from unpkg) replaces parts of a page, such as a list or a search result, without a full reload.

| Part | Location | Role |
|---|---|---|
| Entry point | `cmd/AliceTraINT/main.go` | Loads the configuration, migrates the database and starts the HTTP server |
| Router | `internal/router.go` | Creates the services and registers every route |
| Middleware | `internal/middleware/` | Logging, panic recovery, login check, HTMX checks, error pages and caching |
| Handlers | `internal/handler/` | Read the request, call a service and render a template or JSON |
| Services | `internal/service/` | Business rules: validation, the task queue, uploads to CCDB, docs rendering |
| Repositories | `internal/db/repository/` | Database queries through GORM |
| Models | `internal/db/models/` | Database tables; see [Data model](/docs/data-model) |
| Clients | `internal/jalien/`, `internal/monalisa/`, `internal/ccdb/` | Calls to external services |
| Login | `internal/auth/` | CERN SSO and sessions |
| Templates | `web/templates/` | HTML pages and partials, parsed once at startup |
| Static files | `static/` | CSS, JavaScript and images, served at `/static/` |

Each group of routes (training datasets, training tasks, training machines, the machine queue, docs) has its own handler file with an `Init…Routes` function that registers its routes.

## A request from browser to database

A middleware is a function that takes an HTTP handler and returns a new handler, which does its own work before or after calling the one it wraps (`internal/middleware/middleware.go`). Work that many routes share, such as logging, the login check, the HTMX checks and caching, is written once as a middleware. `middleware.Chain` wraps a handler in the middleware it needs, so each route states its checks in one place and handlers contain only the logic of their page.

Every request passes through `LogMw` and `RecoverMw`, which log the request and turn a panic into a 500 response, and then through the session middleware `LoadAndSave`, which loads the session and saves changes to it. The router then chooses the middleware for the route. The diagram shows the routes that end in a handler; static files, stored results and login are described below it. The last three steps are the usual path, and some handlers skip them: the landing page and the docs never reach the database.

```mermaid
flowchart TD
  accTitle: Request middleware
  accDescr: A request passes LogMw, RecoverMw and the session middleware LoadAndSave, then the router. Routes for training datasets, tasks and machines pass AuthMw, then BlockHTMXMw and ErrorPageMw for full pages or ValidateHTMXMw for partials and file browser changes, and CacheMw on the directory listing route, before the handler. JSON lookups go from AuthMw straight to the handler. The landing page and the docs pass only BlockHTMXMw and ErrorPageMw. Queue routes go straight to the handler. The handler calls a service, which uses a repository to reach the database.

  request([Request]) --> log[LogMw] --> recover[RecoverMw] --> sessions[LoadAndSave] --> router[Router]
  router -->|"/ and /docs"| block[BlockHTMXMw]
  router -->|datasets, tasks, machines| auth[AuthMw]
  router -->|queue routes| handler
  auth -->|full-page routes| block
  auth -->|partials and draft changes| validate[ValidateHTMXMw]
  auth -->|filter choices and draft reads| handler
  validate -->|explore-directory| cachemw[CacheMw]
  block --> errorpage[ErrorPageMw]
  errorpage & validate & cachemw --> handler[Handler]
  handler --> service[Service] --> repository[Repository] --> db[(Database)]
```

`AuthMw` checks the session and puts the logged-in user into the request context. Without a login, it redirects to the landing page.

The two HTMX middleware keep full pages and partials apart. HTMX marks every request it sends with the [request header](https://htmx.org/reference/#request_headers) `HX-Request: true`. A full page, such as `/training-tasks`, includes the header, the navigation and the footer, so loading one through HTMX would nest a second page inside the first. A partial, such as `/training-tasks/list`, is an HTML fragment meant to replace part of a page, so opening it directly in the browser shows an unstyled piece of a page. `BlockHTMXMw` therefore rejects HTMX requests on full pages, and `ValidateHTMXMw` accepts only HTMX requests on partials. Both answer a request of the wrong kind with status 422. The dataset file browser sends the same header on its JSON requests. The JSON lookups behind the searchable pickers and the draft reads (`GET /training-datasets/drafts` and `GET /training-datasets/drafts/{id}`) need only a login.

Handlers report errors as plain text, which HTMX shows in the page and API clients read. When a full page opened in a browser (a GET that accepts `text/html`) fails, `ErrorPageMw` replaces that text with an error page in the app shell, such as **Training task not found** with a link back to the list. Public pages, including the docs and error pages, show the app navigation to signed-in readers and **Docs** and **Sign in** to everyone else, without starting a session for them.

The routes that training modules call (`/training-machines/{id}/training-task` and the `/training-tasks/{id}/…` status and result routes) have no middleware of their own. Their handler checks the machine's secret key from the `Secret-Id` header and answers 401 if it does not match.

Static files under `/static/` and `/docs/static/` are served without a login. Stored result files under `/data/` require a login and return 401 for unauthenticated requests. Adding `?thumbnail=1` to an image URL requests its JPEG preview through the same route, and `?thumbnail=2` requests the larger preview for high-resolution screens.

## Login and sessions

`/login` sends the user to CERN SSO, and CERN SSO sends them back to `/callback`. The web app checks the ID token, creates a user on the first login (matched by the CERN person ID) and stores the user's ID in a session with a new token. The session cookie is `gosessionid`, and a login lasts one hour.

Sessions are kept in the web app's memory by [scs](https://github.com/alexedwards/scs), whose `LoadAndSave` middleware wraps the whole router, so a restart or a new deployment logs everyone out. Membership of the `wut-alice-pidml` e-group is checked by the CERN SSO application, not by the web app.

The landing page and these docs are public. Every page about training datasets, tasks or machines redirects to the landing page when nobody is logged in.

## Caching

Directory listings and AOD searches in JAliEn are slow, so the web app keeps their results in memory for `ALICETRAINT_JALIEN_CACHE_MINUTES` minutes (60 by default). The cache holds rendered `explore-directory` responses keyed by URL and AOD file metadata keyed by search path.

The MonALISA run list is fetched on first use and kept in memory until the web app restarts. Both caches are local to the app process.

The Results atlas counts matching images in PostgreSQL and selects up to six per page. The category filter lists the categories stored for images in that task.

Image uploads generate a JPEG up to 256 pixels on its longest edge beside the original in the configured data directory. The sidecar uses the original filename plus `.thumb.jpg`. The atlas offers a 512-pixel preview, `.thumb@2x.jpg`, to screens with more than one device pixel per CSS pixel, and the app creates it on the first request. On the first preview request for an older image, the same method creates a missing sidecar. Each app process serializes thumbnail creation and publishes completed files by atomic rename. Subsequent requests serve the saved JPEG. Browsers revalidate privately using its ETag. If a source exceeds 16 megapixels or cannot be decoded, the original upload remains available.

### How training dataset drafts work

A dataset draft holds the current search path, its sorted AOD metadata, and the full selection keyed by file path. The app stores this state in memory and associates it with the authenticated user's ID. The creation page puts the opaque draft ID in `/training-datasets/new?draft=<id>` so a reload can restore the selection. **Resume draft** on the dataset index lists the signed-in user's active drafts in groups of 25, newest edit first, using the stored UTC timestamp as the label.

| Draft request | Effect |
| --- | --- |
| `POST /training-datasets/drafts` | Creates a draft. The initial search or subset can be included in the same request. |
| `GET /training-datasets/drafts/{id}` | Returns up to 50 files per pane and the counts and sizes across all pages. |
| `PUT /training-datasets/drafts/{id}/search` | Replaces the search snapshot and preserves files selected from earlier directories. |
| `PUT /training-datasets/drafts/{id}/selection` | Replaces the selection with the requested subset and returns the available files for that path. |
| `PATCH /training-datasets/drafts/{id}/selection` | Adds or removes a file by path. |
| `GET /training-datasets/drafts` | Lists the authenticated user's active draft IDs and last-edited timestamps. |

A search or subset request reads the JAliEn metadata cache and calls JAliEn on a cache miss. Subset selection runs in Go using that result. Paging, resuming, and adding or removing files use the draft's stored metadata. Drafts hold their search snapshots independently of the JAliEn cache's expiry.

On submission, `POST /training-datasets` receives the dataset name and draft ID, reads the entire selection, and uses MonALISA and CCDB to resolve run metadata before writing the dataset to PostgreSQL. A successful save removes the draft. The name lives in the creation form until submission.

The draft store removes inactive drafts after `ALICETRAINT_DATASET_DRAFT_TTL` (one hour by default). Opening or editing a draft extends its lifetime. Listing drafts leaves their expiration and last-edited times alone. Drafts are process-local, so an app restart clears them.

To serve drafts across replicas, put the draft record in a shared store such as Redis, keyed by draft ID. Store the owner ID, search snapshot, selection, and last-edited timestamp together. Apply edits and renew the inactivity TTL atomically so concurrent requests preserve each other's changes. A per-user index can supply the resume list in last-edited order and skip expired drafts. Share the session store as well so each replica can authenticate the user and check draft ownership. JAliEn caches can stay local to each replica because the draft carries its own search snapshot.

## Further reading

The [bachelor's thesis](https://repository.cern/records/2vke6-ss539) that introduced AliceTraINT describes the design of its first version. Several parts have changed since then; where the thesis and these docs disagree, the docs describe the current code.
