---
title: Library and files
description: Where your finished titles live, what HolyArrs adds to them, and how it fits with your media server.
level: Start
---

Set up the folders, subtitles, audio and media server links that decide how your finished titles are stored and played.

## Pages

| Page | What it covers |
|---|---|
| [Library folders](folders.md) | Add the folders that hold movies, shows and music, and read the folder check |
| [Subtitles](subtitles.md) | Choose languages and providers for subtitles |
| [Subtitle scoring](subtitle-scoring.md) | How HolyArrs rates a subtitle before it keeps it |
| [Audio versions](audio-versions.md) | Keep a second language track and match it to your preference |
| [Protected copies](protected-copies.md) | Keep a file safe from replacement |
| [Move to one data folder](move-to-one-folder.md) | Switch separate mounts to one so imports are instant. |
| [Save to device](save-to-device.md) | Save a movie or episode file to the device you are using |
| [Codecs and inspection](codecs-inspection.md) | What HolyArrs reads from each file |
| [Media servers](media-servers.md) | Link Plex, Jellyfin, Emby, Silo, Kodi or Navidrome and map paths between containers |
| [Metadata](metadata.md) | Where names, dates and posters come from, and what your install sends |
| [Data packs](data-packs.md) | Copy Quality Rules and naming patterns between installs with a JSON pack |
| [TRaSH Guides scores](trash-guides.md) | Use a TRaSH Guides profile's scores as Quality Rules points, and sync again later |
| [Trailers](trailers.md) | Turn trailers on or off and fix trailers that do not play |

New install: start with [Library folders](folders.md). The shared-folder layout that keeps imports instant is in [Folders and hardlinks](../start/folders.md).

Movies loads more titles as you scroll. Search, sorting, filter counts and **Select all** cover every matching movie you can see, including movies further down the list.

## Opening a title

A movie or TV show opened from the Library starts on its **Library** tab, at the management controls. Opened from any other page (Explore, New & Popular, Search, Calendar and the rest), it starts on **Overview**.

Change either in **Settings → My account → Preferences**: **Library titles open at** and **Other titles open at**, each **Overview** or **Library**. The choices are saved on your account across devices. A title that is not in your Library yet always opens on Overview. Music pages are unchanged. Returning to the Library keeps your filters.

## Reading the status

**Below good enough** means you already have a copy that falls short of your Quality Rules. For example, **17 · Below good enough** counts 17 episodes or tracks in your Library. A better release may not be available.

**Approved** refers to the request. You can see it before the title comes out, even when no search is running.

## Find shows with missing episodes

Open **Sort and filter** and pick **Has missing episodes** under **Status**. It lists every show with an aired episode that has no file, whether or not it is kept up to date. Open the line under a show to see which episodes. Nothing is searched for or downloaded by picking it.

**Missing** is narrower: it counts only episodes that are kept up to date.

## Show only your titles

Open **Sort and filter** and pick **My Stuff**. It keeps the titles you follow or have watched, requests included. The choice is remembered for you in this browser until you clear it. Unfollowing a title takes it out, unless you have watched it.

## Filter by Library folder

People who manage the Library can open **Sort and filter** and choose a **Library folder** when more than one folder exists for the shelf being shown. Folders use their label, or their path when no label is set.

A title matches if any of its Versions is assigned to that folder, including Versions whose files have not arrived yet. A title with several Versions in the same folder counts once. The counts reflect your other filters.

With a folder chosen, **Search all missing** and **Search all for better copies** search only the Versions in that folder.

The choice stays in the page address after a reload and is included when you save a filter. Choose **Any folder**, select the chosen folder again, or remove its active filter to clear it. A saved choice for a folder that was removed can still be cleared this way.

## Sorting the Library

Open **Sort and filter**, pick a sort under **Sort by**, then **Ascending** or **Descending** under **Order**. A title with no value for the sort stays at the bottom either way.

| Showing | Sorts |
|---|---|
| Movies | Status, Name, Year, Score, Out, Cinema release, Digital release, Physical release, Added, Size, Runtime, Quality |
| TV shows | Status, Name, Next episode, Last aired, Progress, Added, Year, Score, Size, Network, Quality |
| Music | Status, Name, Progress, Added, Size, Next release |
| The whole Library | Name, Year, Score, Added, Size |

### Resolution

In **Movies** or **TV shows**, open **Sort and filter** and pick a **Resolution**, such as **720p**, **1080p** or **4K**. The count is the number of titles with a file at that resolution under the other filters you picked. A movie with several copies, or a show with episodes at different resolutions, appears under each one; a file missing from disk does not count.

Pick the selected resolution again, remove its chip or select **Clear filters** to show every resolution. The page address keeps your choice, and you can save it with **Save this filter**.

### Score

**Score** is the members' average out of 10, shown with a ★. Highest comes first.

- A title needs at least 25 votes to have a score. Titles without one stay at the bottom either way, and so does music in the whole Library.
- While you sort by Score, every view shows it: a Score column first in **Rows**, the first fact in **Banners** and **Overview**, the line under each name on a phone, and a small ★ badge on each poster in **Posters**. Titles without a score show nothing.
- The Score column goes away when you pick another sort, unless you turned it on yourself.
- Music has no score, so the Music sort list leaves it out. A show that has only ever taken its details from TVMaze has none either.
- Titles already in your Library get their score over the next few scheduled refreshes, up to 300 movies and 300 shows each run. To fill every title now, open **Settings > Maintenance**, find **Jobs** and select **Run now** on **Refresh movie details** and **Refresh show details**. With **Refresh movie details** turned off, movies fill only with **Run now**.

### Out

**Cinema release**, **Digital release** and **Physical release** each sort by that one date; a movie without it stays at the bottom. While you sort by one of them, its own column shows that date right after Status. You can also turn the three date columns on for good in the column picker.

**Out** sorts movies by the date they come home: the digital release date when it is known, else the physical date, else the cinema date.

The Out column shows the digital date on its own once it has passed, and **Home release** in front of it while it is still ahead. A movie with no digital date shows its cinema date instead, **Cinemas** in front of a date still to come and **In cinemas** once it has opened. With no cinema date either, the column shows the physical date, or **Not known**.

## Library stats

**Library stats**, under **Sort and filter**, shows what your files are (resolution, codecs, HDR, size) and, with **Read watch history** on, who watched what. **Clean up watched titles** lists titles everyone you pick has finished, biggest first. Requested titles wait for the person who asked. Nothing is removed until you confirm each one.

## Related

- [Downloaders](../downloads/downloaders.md)
- [Health checks](../run/health.md)
