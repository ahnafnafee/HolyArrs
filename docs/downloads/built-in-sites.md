---
title: Built-in sites
description: "Add Knaben, TorrentsCSV, SubsPlease, Nyaa, YTS or IPTorrents as a Source, with no Jackett or Prowlarr in between."
level: Setup
sidebar: { order: 4 }
---

HolyArrs can read 6 torrent sites itself. You do not need Jackett or Prowlarr for them.

Each one becomes an ordinary Source. Priority, use and limits work as on any other Source. See [Sources](sources.md).

## The sites

| Site | For | Needs | Newest list |
|---|---|---|---|
| Knaben | Movies, shows, music | Nothing | Yes |
| TorrentsCSV | Movies, shows, music | Nothing | No, search only |
| SubsPlease | Shows (anime) | Nothing | Yes |
| Nyaa | Shows and movies (anime) | Nothing | Yes |
| YTS | Movies | Nothing | Yes |
| IPTorrents | Movies, shows, music | Your own user ID and passkey | Yes |

All 6 hand out torrents, so you need a torrent Downloader. See [Downloaders](downloaders.md).

## Add a built-in site

1. Open **Settings > Sources**.
2. Press **Add a Source**.
3. Set **Kind of feed** to **Built-in site**.
4. Pick the **Site**.

   You should see the name, **Address** and limits filled in for you.

5. For IPTorrents only, fill in **User ID** and **Passkey**. See below.
6. Press **Save**. HolyArrs tests it right away.

   You should see **Working** under it.

Leave the **Address** as it is. Change it only if the site moved.

After saving, you cannot change the site of a Source. To switch, add a new one.

## How each site behaves

**Knaben** searches by title and sorts by seeders. Its newest list shows the latest uploads.

**TorrentsCSV** only searches. It has no newest list, so turning on **Newest list** for it finds nothing.

**SubsPlease** searches by the show's title alone, because it numbers episodes its own way. Its newest list shows the latest episodes.

**Nyaa** searches its anime categories, best seeded first, with each torrent's seeders, size and info hash. Anime episodes are named "Show - 05", so it searches the title and the episode number, and a season or a movie by the title alone. Anime music videos are left out. Its newest list shows the latest anime uploads.

**YTS** searches the movies on `yts.pw`, by IMDb ID when available or by title. Each encode is a separate Release with its quality, codec, size and seeders. Its newest list shows recent uploads. YTS moved its JSON API to `https://movies-api.accel.li`, which is the default Address; no API key or account is needed.

**IPTorrents** is a private site. It searches with your own account, through the site's own RSS. A search gives the 100 newest matches, with their seeders.

## IPTorrents: user ID and passkey

HolyArrs never signs in for you. Give it these 2 things from your own account:

| Field | What it is | Where to find it |
|---|---|---|
| **User ID** | Your account number, digits only | Open your profile on the site. It is the number in the page's address |
| **Passkey** | The key the site puts in your download links | On your profile page on the site |

HolyArrs keeps the passkey encrypted. The passkey does not run out, so you set this up once. If you reset it on the site, type the new one here.

Treat the passkey like a password. Anyone who has it can download as you.

A Source you added earlier with a cookie keeps working. To switch it, open it, fill in **User ID** and type your passkey into **Passkey**.

## If it does not work

| You see | Try |
|---|---|
| IPTorrents says it needs your user ID and your passkey | Fill in both **User ID** and **Passkey** |
| IPTorrents refused the user ID or the passkey | Check both against your profile page. The user ID is digits only |
| TorrentsCSV never grabs new episodes on its own | Expected. It has no newest list. Searches still work |
| The site answers with something odd | The site may be down or have moved. Try **Test** later, or fix the **Address** |
| Nothing is found for music on SubsPlease | Expected. SubsPlease only has shows |
| Nothing is found for music on Nyaa | Expected. HolyArrs only reads Nyaa's anime |

<details class="ha-more">
<summary>For experts</summary>

Each site starts with polite limits: one call at a time with a gap, and a cap per hour. Knaben, TorrentsCSV and SubsPlease wait 2 seconds between calls and allow 100 searches an hour. YTS waits 2.5 seconds and allows 100 an hour. Nyaa waits 5 seconds and allows 200 an hour, as a show in absolute order asks one search per episode. The same Nyaa search made again within 2 minutes uses the answer it already has, and does not count. IPTorrents waits 3 seconds and allows 60 an hour. Change them under the Source's limits like any other Source.

Searches use the title plus `S01E02` or `S01` for shows, the year for movies (except YTS, which uses IMDb ID or title), and artist and album for music. Nyaa uses the title plus the episode number (`12`) for an episode, both ways for 1 to 9 (`05` or `5`, in one search), and the title alone for a season or a movie.

</details>

## Related

- [Sources](sources.md)
- [Downloaders](downloaders.md)
