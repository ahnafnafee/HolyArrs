# Contributing to HolyArrs with a coding agent

Read the [README](README.md) for the project's scope and the [contribution guide](.github/CONTRIBUTING.md) for its rules. HolyArrs is one self-hosted app for shows, movies and music. It works with the Downloaders and media servers people already run.

## Before changing anything

- Search open and closed issues and pull requests for the same work. Open an issue or comment on the existing one before submitting a patch. Explain what you want to change and why.
- For a small fix or change, you can open a pull request with a link to the issue without waiting for a reply. For a new feature or a big change, agree on the scope with the maintainer in the issue before building it. Keep each pull request to one fix or feature.
- Use the [community forum](https://community.holyarrs.com) for questions and early ideas. Follow the [security policy](.github/SECURITY.md) to report vulnerabilities privately.

## Work within the app's modules

- Use the [architecture guide](docs/dev/architecture.md) and [module rules](docs/dev/modules.md) to find where the change belongs. Use a module's Go service or frontend `index.ts` across module boundaries. Keep SQL in the owning module's store files and route outside calls through `core/outbound`.
- Keep user-facing wording as it is unless wording is the task. Update the relevant user docs when behavior changes.
- Put new app text in the English message files under `app/frontend/src/lib/core/i18n/messages/en/`, not in the page itself.
- Settings pages share one look from `app/frontend/src/routes/(frame)/settings-content.css`. Each section is a card, and its headings, labels, fields, help and buttons line up on the card's start edge. Change that file rather than adding a page override, use logical properties such as `margin-inline-start` and `text-align: start` so right-to-left languages mirror, and check Settings > Folders still looks the same.
- Other languages live in HolyArrs/HolyArrs-Languages, not here. Its packs for a version must be published before the release.
- Keep stored and sent names as they are: tables, columns, settings keys, JSON fields, job names and API paths. Add new ones, never rename old ones.
- A database change is a new numbered SQL file in `app/backend/internal/core/database/migrations/main/` (or `events/` for history rows). Take the next free number and never edit a released one.
- Comments say why the code does something. No issue numbers, dates, names or em dashes in comments.
- A new feature that ships switched off registers a held-back switch; see [Setup](docs/dev/setup.md#turn-on-a-held-back-feature).

## API and docs

- Routes live in each module's `routes.go`, each with the permission it needs. `openapi.json` is built from them and `TestOpenAPIGenerated` fails when they drift. After a route change, update `openapi.json` and the route snapshot in the same change, then rewrite [API routes](docs/dev/api-routes.md) with `go run ./app/backend/tools/apidoc`. See [The HolyArrs API](docs/dev/api.md).
- User docs live in `docs/<section>/` and build into the docs site. Use the words the app shows on screen. `TestNoBannedWords` in `app/backend/cmd/holyarrs` checks the app, the docs and the README for words HolyArrs does not use.

## Plugins

- Plugins are not in this repo. Their source, catalog and publish workflows live in [HolyArrs/HolyArrs-Plugins](https://github.com/HolyArrs/HolyArrs-Plugins). A community plugin lives in its author's own repo and is listed in that repo's `catalog/active/`.
- A plugin is one Linux program with a `holyarrs-plugin.json` file. It runs in a sandbox and reaches only the websites, folders and events the owner approved. The manifest, events, hooks and sandbox are in [Plugins](docs/dev/plugins.md).
- Build and try a plugin on your own server with developer mode; see [Developer mode](docs/dev/plugins.md#developer-mode). Only plugins signed by HolyArrs install for everyone, and maintainers publish them.
- Change this repo only when the plugin system itself must change (a new hook, event or permission). Open an issue first.

## Check and submit the work

- Follow [Setup](docs/dev/setup.md) and [Testing](docs/dev/testing.md). Rebuild the embedded web app before running Go checks that serve it. Run the relevant regression tests and the browser project for any page you changed. Use stand-ins for outside services and a separate test config and library.
- The usual checks, from the repo root:

  ```sh
  npm --prefix app/frontend ci
  npm --prefix app/frontend run build
  go vet ./...
  go test ./...
  go test -tags structure ./app/backend/tools/structurecheck
  npm --prefix app/frontend run check
  npm --prefix app/frontend run lint
  npm --prefix app/frontend run test
  npm --prefix app/frontend run e2e -- --project=<area>
  ```

- Fill in the [pull request template](.github/PULL_REQUEST_TEMPLATE.md). Link the issue, explain the change, and list the commands and manual checks you actually ran. Call out anything you could not verify.
- For a visual change, add before and after screenshots at desktop and phone width to the pull request.
- Title commits and pull requests as `Area: what changes`, for example `Downloads: show the reason a grab failed`. Keep the body to plain sentences, without footers or trailers added by tools.
- Have the contributor review the patch and own the submission. On the first pull request, the contributor should respond to the bot after reading the [CLA](.github/CLA.md). Maintainers review pull requests before merging.
