# Giveaway

A sign-in-only team catalogue for tracking giveaway programs from Instagram and other sources. The source repository is public; the app does not publish your catalogue, make entries on your behalf, or fetch social posts.

The project follows [Gumchord](https://github.com/ditrois/gumchord)'s Laravel Go v0.2.0 + SQLite architecture: routes, handlers, migrations, and server-rendered HTML. The UI and stylesheet are embedded in the executable; no frontend toolchain is necessary.

## Run locally

Install Go **1.27.5** or later, then run from the repo root:

```sh
cp .env.example .env
mkdir -p storage
go run . key:generate
go run . migrate
go run . user:create you@example.com
go run . serve
```

Open [http://127.0.0.1:8517](http://127.0.0.1:8517) and sign in with the account you created. The CLI prompts for a password; no accounts or default passwords are shipped. Every signed-in user is a trusted workspace editor. There is no public registration.

To add the four Instagram links supplied when the project was created, run:

```sh
go run . db:seed instagram-sources
```

The command is optional and safe to rerun. It creates source-only drafts; organizers, prizes, rules and dates must be checked manually. Instagram post and reel links are normalized to remove sharing parameters and prevent duplicate records.

## Workflow

1. Save a title and an original source link. Leave unverified fields blank and start in Draft.
2. Record the organizer, platform, prizes and value, winner count, entry instructions, eligibility and region, official rules, entry dates and time zone, results, and notes as available.
3. Add one category and up to 20 labels. Create or rename terms under **Categories & labels**. Search by title, source URL, organizer, summary, or prize, and combine filters for status, platform, category, and label.
4. Update the status as the giveaway progresses. **Archived** hides the record from the default catalogue without deleting it; use the Archived filter to find it. A past deadline is flagged on an Open detail page, but the app does not change its status automatically.

## Operations

Local development binds to loopback. For a hosted workspace, use HTTPS, set `APP_ENV=production` and the real `APP_URL`, protect the application key and database, and put the SQLite storage directory on a persistent volume. Back up SQLite with a consistent snapshot (e.g. the SQLite backup command) rather than copying only the database file while writers are active. Do not add private contact details to giveaway records. No production deployment or schedules are configured.

## Verify

```sh
go mod verify
go test -race ./...
go vet ./...
CGO_ENABLED=0 go build -trimpath -o bin/giveaway .
```
