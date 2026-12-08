# Paste My Taste 🎶

[![MIT License](https://img.shields.io/badge/license-MIT-blue.svg)](https://github.com/dewey/paste-my-taste/LICENSE)

Paste My Taste turns your listening history on [ListenBrainz](https://listenbrainz.org) into a short, shareable post: your top genres and top artists for a time period, optionally with artist links in a Reddit-compatible Markdown format.

**It's available at [pastemytaste.site](https://pastemytaste.site).**

> **Paste My Taste uses ListenBrainz now, not Last.FM.** In December 2026 the Last.FM API started requiring a Pro subscription for the calls this site needs, so every lookup failed. If your history is on Last.FM, you can [import it into ListenBrainz](https://listenbrainz.org/settings/import/).

## Using it

Enter your ListenBrainz username, or paste your profile link like `https://listenbrainz.org/user/deweynaut/`. Then pick a period and the number of artists. The periods are ListenBrainz's statistics ranges: this week, last week, this month, last month, last quarter, last half year, this year, last year and all time. ListenBrainz recalculates statistics regularly, and accounts with little recent activity often only have them for "last year" and "all time".

Genres come from MusicBrainz via ListenBrainz's artist data. Every result has its own URL, so you can share or bookmark it.

If you need a demo username, try mine: [deweynaut](https://listenbrainz.org/user/deweynaut/).

## History

Paste My Taste is a replacement for the original site of the same name, which went offline. It was available at pastemytaste[.]com until December 2022, when the domain expired by accident. It started as a Vue app on top of the Last.FM API and is now a single Go binary on top of ListenBrainz.

## Configuration and Operation

### Environment

The following environment variables are available, they all have sensible defaults and don't need to be set explicity. ListenBrainz doesn't need an API key.

- `ENVIRONMENT`: Environment can be `prod` or `develop`. `develop` sets the loglevel to `info` (Default: `develop`)
- `PORT`: Port that PMT is running on (Default: `8080`)


There are two available storage backends right now. An in-memory and a disk backed implementation. Depending on which one you choose
there are additional options you can set.

- `STORAGE_BACKEND`: Set to `memory` to keep everything in-memory or `persistent` to persist the cache to disk. (Default: `memory`)

**In Memory**

- `CACHE_EXPIRATION`: The expiration time of the cache in minutes (Default: 30)
- `CACHE_EXPIRED_PURGE`: The interval at which the expired cache elements will be purged in minutes (Default: 60)

**Persistent**

- `STORAGE_PATH`: Set the storage location of the cache on disk. (Default: `/pmt-data`)



### Running in development

It's a single Go binary with the page embedded, there's no frontend build. In the root directory of the project:

```
go run .
```

### Run with Docker

`docker compose up -d` runs the published image from `ghcr.io/dewey/paste-my-taste` with the options in `docker-compose.yml`.

### Deployment

Every push to `master` is tested, built into `ghcr.io/dewey/paste-my-taste` and deployed to the `pastemytaste.site` Dokku app by GitHub Actions (`.github/workflows/ci.yml`).
