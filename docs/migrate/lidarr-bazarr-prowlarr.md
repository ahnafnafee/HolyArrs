---
title: Lidarr, Bazarr and Prowlarr
description: What comes over from Lidarr, Bazarr, Prowlarr, qBittorrent and SABnzbd when you import into HolyArrs.
level: Setup
sidebar: { order: 3 }
---

Import your music, subtitle languages, Indexers and Downloaders. The steps match [Import from other apps](index.md); this page lists what each app brings.

## Import them

1. Open **Settings > Import from Old Apps** and click **Add an app** for each app.
2. Type the address and API key, and click **Check connection**. For qBittorrent, type the user name and password, or its API key on version 5.2 and later.
3. Read each app, then go through **What to import** and **Import**. You should see each app's groups in **What to import**.

## Lidarr

| From Lidarr | In HolyArrs |
| --- | --- |
| Library folders | Library folders for music. |
| Artists | Titles, matched by MusicBrainz id, folders and files in place. A watched artist gets **Keep up to date**. Nothing is searched for. |
| Quality profiles | The closest **Quality Rules** preset (Lossless first, Lossy 320 or V0, Any music). |
| Exclusions | The **Never-add** list. |
| Untagged default wait rule | Waits on the matched Quality Rules, up to 7 days. |
| Indexers, download clients, remote path mappings, naming, notifications | Same as for [Sonarr and Radarr](sonarr-radarr.md#what-comes-over). |

Stays behind: metadata profiles, import lists for music, custom formats, release word rules and tags.

## Bazarr

| From Bazarr | In HolyArrs |
| --- | --- |
| Default language profile | Default subtitle languages. |
| Sites that need no account: Podnapisi, Gestdown, YIFY Subtitles, TVsubtitles, BSPlayer, NapiProjekt and Titlovi (Napisy24 needs your own account, so it is added by hand) | **Subtitle sites**, one of each kind. A kind already here is left alone. |

Stays behind: other subtitle sites and their accounts. HolyArrs reaches Addic7ed through Gestdown with no account, so add Gestdown under **Settings > Subtitles**. For a site with an account, type it there or use [Import keys from a file](import-secrets.md).

## Prowlarr

| From Prowlarr | In HolyArrs |
| --- | --- |
| Torznab, Newznab and RSS indexers | **Indexers**, added paused and blocked from your home network. A torrent indexer brings its **Seeding goal**. |
| An indexer's query limit, grab limit and limits unit | The Indexer's **Limits**: searches and picks per window of a day or an hour. A limit over 10,000 becomes 10,000. |
| An indexer's sync profile | **RSS monitoring**, **Automatic searches** and **Choose a release** under **Use it for**, and **Fewest seeders**. A seeder number on the indexer itself comes first. |
| Download clients | **Downloaders**, added paused. |

Importing again leaves an Indexer that is here as it is. When its limits or use differ from Prowlarr, the import says so.

Stays behind: app links, indexer proxies and notification kinds HolyArrs does not have.

Import Prowlarr together with Sonarr and Radarr, or before or after them. The indexers Prowlarr put in those apps are not added again: each one is the same Indexer as its Torznab, Newznab or RSS indexer in Prowlarr. A site definition in Prowlarr is not moved, so its copy in Sonarr and Radarr comes over once, through Prowlarr. See [The same indexer in more than one app](sonarr-radarr.md#the-same-indexer-in-more-than-one-app).

Indexers at a Prowlarr address (the copies in Sonarr and Radarr of Prowlarr's site definitions) still search through Prowlarr, so keep it running. If it stops, those Indexers say Prowlarr isn't answering.

:::tip
To keep Prowlarr running and let it push Indexers into HolyArrs instead, see [Old-app API](../reference/old-app-api.md).
:::

## qBittorrent and SABnzbd

| From | In HolyArrs |
| --- | --- |
| qBittorrent, SABnzbd | A **Downloader**, added paused. The password or key you typed here is saved with it. |

Stays behind: download categories and SABnzbd's usenet servers.

## Before you turn things on

Type each key the report lists and resume each item. See [After the import](index.md#after-the-import).

## If it does not work

| Symptom | Cause | Fix |
| --- | --- | --- |
| qBittorrent read fails | Wrong user name or password, or the key on a version before 5.2. | Use the user name and password from qBittorrent's Web UI settings. |
| A Downloader at home does not answer | **May reach the local network** is off. | Turn it on for that Downloader. |
| A subtitle site is off | It needs an account, which an import cannot bring. | Type the account under **Settings > Subtitles**, then turn it on. |

## Related

- [Import from other apps](index.md)
- [Read your old apps](what-is-read.md)
- [Request apps](requests-apps.md)
