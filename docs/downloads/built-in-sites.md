---
title: Built-in sites
description: "Add Knaben, TorrentsCSV, SubsPlease, Nyaa, YTS, The Pirate Bay, LimeTorrents, Tokyo Toshokan, Bangumi Moe, TorrentDownload, 1337x, Torrent9, BigFANGroup, ACG.RIP, EZTV, Internet Archive, Mikan, IPTorrents, TorrentDay, TorrentLeech or any UNIT3D tracker as an Indexer, with no Jackett or Prowlarr in between."
level: Setup
sidebar: { order: 4 }
---

HolyArrs can read 20 torrent sites itself, and any tracker that runs UNIT3D. You do not need Jackett or Prowlarr for them.

Each one becomes an ordinary Indexer. Priority, use and limits work as on any other Indexer. See [Indexers](sources.md).

## The sites

| Site | For | Needs | Newest list |
|---|---|---|---|
| Knaben | Movies, shows, music | Nothing | Yes |
| TorrentsCSV | Movies, shows, music | Nothing | No, search only |
| SubsPlease | Shows (anime) | Nothing | Yes |
| Nyaa | Shows and movies (anime) | Nothing | Yes |
| YTS | Movies | Nothing | Yes |
| The Pirate Bay | Movies, shows, music | Nothing | Yes |
| LimeTorrents | Movies, shows, music | Nothing | Yes |
| Tokyo Toshokan | Shows and movies (anime) | Nothing | Yes |
| Bangumi Moe | Shows and movies (anime) | Nothing | Yes |
| TorrentDownload | Movies, shows, music | Nothing | Yes |
| 1337x | Movies, shows, music | Nothing | Yes |
| Torrent9 | Movies and shows | Nothing | Yes |
| BigFANGroup | Movies, shows, music | Nothing | Yes |
| ACG.RIP | Shows and movies (anime) | Nothing | Yes |
| EZTV | Shows | Nothing | Yes |
| Internet Archive | Movies, shows, music | Nothing | No, search only |
| Mikan | Shows and movies (anime) | Nothing | Yes |
| IPTorrents | Movies, shows, music | Your own user ID and passkey | Yes |
| TorrentDay | Movies, shows, music | Your browser cookie | Yes |
| TorrentLeech | Movies, shows, music | Your browser cookie | Yes |
| UNIT3D | Movies and shows | The tracker's address and your API token | Yes |

All of them hand out torrents, so you need a torrent Downloader. See [Downloaders](downloaders.md).

## Suggested sites

With no Indexers yet, **Settings > Indexers** and the first run setup show **Suggested sites**: Knaben, The Pirate Bay, YTS, EZTV, Nyaa and SubsPlease. They need no account. Press one to add it; HolyArrs tests it right away.

In Settings, **More built-in sites** lists all the others. Filter them by **Movies**, **TV shows**, **Music** or **Anime**. Each says what it serves, its language when it is not English, and whether it needs your account. A site that needs your account (IPTorrents, TorrentDay, TorrentLeech, UNIT3D) opens **Add an Indexer** with the site filled in. **Add an Indexer** shows the same list.

A site you already have, also through Jackett or Prowlarr, is left out. Setup does not show the list after an import.

The owner also finds every built-in site under **Add-ons** > **Indexers**, with the ones already added marked **Added**. Filter by **Category**, **Language**, **Protocol**, **Access** and **Status**, or sort by a column. **Add** adds an open site right away; a site that needs your account opens **Add an Indexer**. **Status** shows how the site answered the last check by the HolyArrs indexers website. The **+** button opens **Add an indexer**, where you can also ask for a site on GitHub.

## Add a built-in site

1. Open **Settings > Indexers**.
2. Press **Add an Indexer**.
3. Set **Kind of feed** to **Built-in site**.
4. Pick the **Site**.

   You should see the name, **Address** and limits filled in for you.

5. For IPTorrents, fill in **User ID** and **Passkey**. For TorrentDay and TorrentLeech, paste your **Cookie**. For UNIT3D, type the tracker's **Address** and your **API token**. See below.
6. Press **Save**. HolyArrs tests it right away.

   You should see **Working** under it.

Leave the **Address** as it is. Change it only if the site moved.

After saving, you cannot change the site of an Indexer. To switch, add a new one.

## How each site behaves

**Knaben** searches by title and sorts by seeders. Its newest list shows the latest uploads.

**TorrentsCSV** only searches. It has no newest list, so turning on **RSS monitoring** for it finds nothing.

**SubsPlease** searches by the show's title alone, because it numbers episodes its own way. Its newest list shows the latest episodes.

**Nyaa** searches its anime categories, best seeded first, with each torrent's seeders, size and info hash. Anime episodes are named "Show - 05", so it searches the title and the episode number, and a season or a movie by the title alone. Anime music videos are left out. Its newest list shows the latest anime uploads.

**YTS** searches the movies on `yts.pw`, by IMDb ID when available or by title. Each encode is a separate Release with its quality, codec, size and seeders. Its newest list shows recent uploads. YTS moved its JSON API to `https://movies-api.accel.li`, which is the default Address; no API key or account is needed.

**The Pirate Bay** searches `apibay.org` by IMDb ID for movies when available or by title across movies, shows and music, and reads recent audio and video uploads for its newest list.

**LimeTorrents** searches its RSS feed by title across movies, shows and music, and reads recent uploads for its newest list.

**Tokyo Toshokan** searches its anime RSS feed by title and episode number, and reads recent anime uploads for its newest list.

**Bangumi Moe** searches its anime JSON API by title and episode number, and reads the first page of latest uploads for its newest list.

**TorrentDownload** searches `torrentdownload.info` by title across movies, shows and music, and reads the home page list for its newest uploads.

**1337x** searches `1337x.to` by title across movies, shows and music, reads category listings for its newest list, and resolves the magnet link when grabbing a release.

**Torrent9** searches `www7.torrent9.to` by title across movies and shows, reads `/home/` for its newest list, and resolves the magnet link when grabbing a release.

**BigFANGroup** searches `bigfangroup.org`, a Russian-language site, by title across movies, shows and music, and reads recent uploads for its newest list.

**ACG.RIP** searches its RSS feed by title and reads recent uploads for its newest list. It gives no seeder counts.

**EZTV** finds episodes only by the show's IMDb ID, so a show without one finds nothing there. Its newest list shows recent episodes.

**Internet Archive** searches `archive.org` for items with a torrent: public domain and freely shared films, shows and music. It has no newest list and gives no seeder counts.

**Mikan** searches its RSS feed by title and reads recent uploads for its newest list. It gives no seeder counts.

**UNIT3D** is the software many private trackers run. HolyArrs asks the tracker's API by the movie's or show's ID, then by name when that finds nothing. Where a release has MediaInfo, the audio languages come from it instead of the name. Disc releases use their BDInfo the same way. Releases show **Freeleech** and **Double upload** as the tracker marks them, and **Freeleech only** works as on a Torznab feed. Older UNIT3D versions are read too.

**IPTorrents** is a private site. It searches with your own account, through the site's own RSS. A search gives the 100 newest matches, with their seeders.

**TorrentDay** and **TorrentLeech** are private sites. Each searches with your own account, through the site's own list, and hands out files only to your signed-in browser, so HolyArrs fetches each file with your cookie and sends the file to your Downloader. TorrentLeech shows upload times in your account's time zone, so set the account to UTC for right ages.

## TorrentDay and TorrentLeech: browser cookie

HolyArrs never signs in for you. Sign in to the site in your browser, copy the whole Cookie line from a request to the site, and paste it into **Cookie**. HolyArrs keeps it encrypted and never puts it in a link.

If your browser passed a bot check to get there, also paste its **Browser user agent**.

A cookie runs out when you sign out or the site ends your session. HolyArrs then says the site no longer takes the cookie: copy a fresh one.

Treat the cookie like a password. Anyone who has it can use your account.

## UNIT3D: address and API token

Type the tracker's address (for example `https://tracker.example`) and the API token from your settings on the tracker. You can add as many UNIT3D trackers as you like, each as its own Indexer.

The download links the tracker sends hold your own download key. HolyArrs never stores it: when it sends a release to your Downloader, it asks the tracker for a fresh link, so a key you reset on the tracker keeps working.

## IPTorrents: user ID and passkey

HolyArrs never signs in for you. Give it these 2 things from your own account:

| Field | What it is | Where to find it |
|---|---|---|
| **User ID** | Your account number, digits only | Open your profile on the site. It is the number in the page's address |
| **Passkey** | The key the site puts in your download links | On your profile page on the site |

HolyArrs keeps the passkey encrypted. The passkey does not run out, so you set this up once. If you reset it on the site, type the new one here.

Treat the passkey like a password. Anyone who has it can download as you.

An Indexer you added earlier with a cookie keeps working. To switch it, open it, fill in **User ID** and type your passkey into **Passkey**.

## If it does not work

| You see | Try |
|---|---|
| IPTorrents says it needs your user ID and your passkey | Fill in both **User ID** and **Passkey** |
| TorrentDay or TorrentLeech needs your browser cookie, or no longer takes it | Sign in on the site and paste a fresh **Cookie** |
| IPTorrents refused the user ID or the passkey | Check both against your profile page. The user ID is digits only |
| TorrentsCSV or Internet Archive never grabs new episodes on its own | Expected. It has no newest list. Searches still work |
| The site answers with something odd | The site may be down or have moved. Try **Test** later, or fix the **Address** |
| Nothing is found for music on SubsPlease | Expected. SubsPlease only has shows |
| Nothing is found for music on Nyaa | Expected. HolyArrs only reads Nyaa's anime |

<details class="ha-more">
<summary>For experts</summary>

Each site starts with polite limits: one call at a time with a gap, and a cap per hour. Knaben, TorrentsCSV and SubsPlease wait 2 seconds between calls and allow 100 searches an hour. YTS waits 2.5 seconds and allows 100 an hour. Nyaa waits 5 seconds and allows 200 an hour, as a show in absolute order asks one search per episode. The same Nyaa search made again within 2 minutes uses the answer it already has, and does not count. IPTorrents waits 3 seconds and allows 60 an hour. Change them under the Indexer's limits like any other Indexer.

Searches use the title plus `S01E02` or `S01` for shows, the year for movies (except YTS, which uses IMDb ID or title), and artist and album for music. Nyaa uses the title plus the episode number (`12`) for an episode, both ways for 1 to 9 (`05` or `5`, in one search), and the title alone for a season or a movie.

</details>

## Related

- [Indexers](sources.md)
- [Downloaders](downloaders.md)
