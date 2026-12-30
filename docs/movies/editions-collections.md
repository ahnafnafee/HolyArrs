---
title: Editions and collections
description: Ask for a certain cut of a movie, keep several cuts side by side and see a collection together.
level: Start
---

Get the cut you want, keep more than one, or see a movie collection as a group.

Each Version of a movie asks for its own edition. One movie can have a Theatrical HD, a Theatrical 4K and a Director's Cut HD Version.

## Ask for an edition

1. Open the movie.
2. Add or edit a Version.
3. Set its edition and save.

You should see the edition on the Version. Searches for that Version look for that cut, and imports check it again before HolyArrs places the file. A Version with no edition takes any cut.

An upgrade keeps the cut already in place. If the copy in place names a cut, such as Director's Cut, a new file that does not name the same cut waits under **Review**. Remastered, Theatrical and Criterion name the cut a plain release already has, so a copy named any of them does not stop an upgrade.

Upgrading HolyArrs does not relabel existing Versions or files as theatrical.

## Send each Version to its own downloader or category

A movie or show Version can have its own Downloader, its own category, or both. For example, an HD Version and a 4K Version can go to two qBittorrent instances, or to one instance under two categories with their own save paths.

1. Add your Downloaders under **Settings > Downloaders**.
2. For a movie, open the actions menu on a Version and choose **Download settings**. For a show, press **Change** on the Version. You can also set both while adding a Version.
3. Under **Download with**, choose a Downloader. **Automatic** uses the usual Indexer, title tags and Downloader priority.
4. Under **Category**, type a category. Leave it empty to use the Downloader's own category.
5. Save.

A Version's Downloader takes priority over a Downloader set on the Indexer. It only applies to downloads it can handle: a torrent Downloader has no say over Usenet releases. If the chosen Downloader is down, HolyArrs waits and does not send to another one.

qBittorrent makes a new category itself. In SABnzbd and NZBGet, make the category there first. A Downloader's "after import" category still applies once the download is imported.

## Keep a 3D copy with a second Version

You do not need a second HolyArrs for 3D. One Version of a movie can take only 3D releases, with its own folder, searches and upgrades. Your other Versions keep blocking 3D, so they never grab it by mistake.

1. Open **Settings > Quality Rules**, open the rules your movies use and press **Make a copy**. Name the copy, for example 3D.
2. Under **Must have**, add **3D**. The built-in rules list 3D under **Never**; adding it to **Must have** takes it out of **Never**.
3. Check **Size**. 3D releases are often bigger than normal ones, so raise the largest size if it is low. Save.
4. Open the movie and press **Add a Version**.
5. Set **Pick rules for this Version** to the 3D rules and **Library folder for this Version** to your 3D folder.
6. Press **Add version**.

You should see the new Version with its folder. Searches for it take only releases marked 3D. Add the same Version on each movie you want in 3D.

## See a collection

A collection is a movie series, such as every Dune film. HolyArrs groups movies by the collection their movie details list, never by names or folders.

1. Open **Library** and pick **Movies**.
2. Open the sort and filter panel and turn on **Group by collection**.
3. To see the movies you lack too, turn on **Show missing movies** in the same panel and use any view but **Posters**.

You should see each collection with its movies under it, and with step 3 the movies you lack; **Add all** adds that collection's, and **Add all missing** at the top of the Library adds every collection's. To see one collection, pick it under **Collection** in the same panel.

Turn on **Keep complete** next to a collection's missing movies to have HolyArrs add its released movies you don't have, once a day. They go to the folder and Quality Rules of the collection's movie you added last and are searched for at once. A movie you removed or put on the Never-add list is not added.

## Remove a collection

:::caution
Deleted files move to the holding folder. HolyArrs removes them for good after the holding days (7 by default).
:::

1. Open the collection.
2. Pick the movies to remove and choose whether to delete their files.
3. Press **Review removal**. It lists every movie and file HolyArrs will touch.
4. Press **Confirm this exact selection**.

You should see each movie marked removed, skipped or failed.

Files stay by default. Files HolyArrs imported or adopted move to the holding folder, as when you [delete one movie](organise.md#delete-a-movie). HolyArrs never touches files it does not own, and never deletes the collection folder.

## Choices

### When the edition is unclear

A finished download with an unknown or conflicting edition waits under **Review** on [Movie downloads](downloads.md#settle-a-movie-in-review).

1. Check the file yourself.
2. Press **Set edition** and pick the cut.
3. Press **Save and try again**.

HolyArrs records your choice. It skips no other check.

### Names for your media server

New files with a known edition get the Plex edition tag in the name, for example `{edition-Director's Cut}`. Existing files keep their names until you [rename them](organise.md#rename-files).

HolyArrs reads the tag too, on a file or on its movie folder: the text inside is the edition, as written. Files already in your library get it at the next library rescan.

Plex has its own rules for showing editions. Jellyfin and Emby group versions differently and may not show the tag as a separate edition.

### What a collection removal does

- **Something changed after the review**, such as a new file or a protected copy: HolyArrs refuses and asks you to review again.
- **A movie with a protected copy** is skipped, unless you also delete files and confirm the protected copy.
- **A failure** does not undo the others. Press **Review remaining movies** to try the rest again.
- **Outside lists** may add a removed movie again later, unless you add it to the Never-add list.

## If it does not work

**A download keeps stopping for an edition.**
Cause: the release name does not say which cut it is.
Fix: set the edition yourself on the Review row.

**My media server shows one movie, not two cuts.**
Cause: the media server's own edition support.
Fix: check its documentation for editions or versions.

**A collection removal says to review again.**
Cause: a file or protected copy changed after the review.
Fix: press **Review removal** again and confirm the new list.

## Related

- [Organise movies](organise.md)
- [Movie downloads](downloads.md)
- [Search for movies](search.md)
