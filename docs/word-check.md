# Word check (for people working on HolyArrs)

HolyArrs uses its own words. The list is `bannedWords` in `app/backend/cmd/holyarrs/words_test.go`. A few upstream coined words must never appear on screens, in the docs, in the API file or in the plans.

## What checks it

- `go test ./app/backend/cmd/holyarrs -run TestNoBannedWords`: the web app source, `docs/`, `README.md`, every name and description in `openapi.json`, and the `plans` folder when it sits next to the repo.
- `go test ./app/backend/internal/core/webserver -run TestNoBannedWords`: the built app.
- `npm --prefix app/frontend run build` runs `app/frontend/scripts/check-words.mjs` over the source and the built app.

CI runs all of them, but CI has only the repo, so the plans part is skipped there.

## Run it locally, plans included

```sh
HOLYARRS_REQUIRE_PLANS=1 go test ./app/backend/cmd/holyarrs -run TestNoBannedWords
```

`HOLYARRS_REQUIRE_PLANS=1` makes the check fail if the plans folder is missing instead of skipping it, and prints `file:line` for each word found. The few allowed places (rule lines that name the words to avoid, and the research-side run plan) are listed with their reason in `wordExceptions` in `app/backend/cmd/holyarrs/words_test.go`; add one only with a logged decision.
