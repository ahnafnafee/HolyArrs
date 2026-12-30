---
title: Media servers
description: Connect Plex, Jellyfin, Emby or Silo so new imports, renames and deletes show up without waiting for a full scan.
level: Setup
---

Make new movies, shows and music appear in Plex, Jellyfin, Emby or Silo right after import.

HolyArrs tells the server to look at a folder again after it imports, renames, moves or deletes files there.

## Before you start

- You can open the server's address from the machine that runs HolyArrs.
- You have a Plex token, or an API key for Jellyfin or Emby (make one in the server under Dashboard, API keys). For Silo, see [Silo](#silo-preview).
- You know where the server sees your media folders. In Docker, that is the path inside the server's container.

## Add a media server

1. Open **Settings > Media servers**.
2. Select **Add a media server**.
3. Pick the **Kind**: Plex, Jellyfin, Emby, Silo, Kodi or Navidrome / Subsonic. You cannot change it later.
4. Enter a **Name**. Each server needs its own, up to 80 characters.
5. Enter the **Address** with `http` or `https`, such as `http://192.168.1.10:32400` for Plex, `http://192.168.1.10:8096` for Jellyfin and Emby, `http://192.168.1.10:8090` for Silo, or `http://192.168.1.10:4533` for Navidrome.
6. Paste the **Plex token**, or the **API key** for Jellyfin, Emby and Silo.
7. Select **Save**, then **Test** on the new card. You should see the library names (Plex), the server name and version (Jellyfin, Emby), or Silo and its version.

:::caution
If the server sees your files under another path, for example in another container, scans find nothing new. Set the path pair under [Paths](#paths).
:::

## Kodi

HolyArrs asks Kodi to scan each new folder and to clean out removed ones. The connection uses the user name and password of Kodi's web server (Kodi's **Settings > Services > Control**).

- **Watched**: with **Read watch history** on, HolyArrs reads what Kodi has played every 30 minutes. Kodi keeps one play count for the profile in use, not one per person, so it shows as one account. It counts in your Watched marks (the owner's), in **Watched by anyone** and in watched clean-up.
- **Marking watched (API)**: the owner can mark a movie or an episode with `PUT /api/v1/titles/{id}/watched`, for example `{"watched": true, "season": 1, "episode": 2}` (leave out `season` and `episode` for a movie, add `last_played` for an earlier time). HolyArrs writes it to Kodi within 30 minutes, and keeps trying while Kodi is off. A play Kodi saw after that time wins.
- Kodi stores times without a time zone, so run HolyArrs with the same time zone as the Kodi box (`TZ`).

## Navidrome or Subsonic

For music. Enter its address (usually port `4533`), user name and password. HolyArrs tells it to look again after music changes.

## Silo (preview)

Silo is still before its first stable release, so its API may change. HolyArrs marks it as a preview: a Silo update can stop updates from working until HolyArrs catches up.

- **Address**: the one you open Silo's web app at (port `8090` in Silo's Docker file). Not its Jellyfin-compatible port (`8096`): that port is optional, and HolyArrs does not use it.
- **API key**: make a key in Silo with full access, with no scopes. HolyArrs starts scans, and Silo has no scope for that yet, so a scoped key is turned down. In the first-run wizard you can sign in with a Silo admin account instead: HolyArrs then makes a key named HolyArrs on Silo. A Silo profile with a PIN stops that; paste a key then.
- **Movies and shows only**: Silo has no music, so music folders are never sent.
- **Libraries**: movie and TV libraries can be picked and scanned. Mixed libraries are not listed, but their folders still get updates.
- **Docker and Unraid**: Silo's Unraid template mounts your media under its own path. Set the [path pair](#paths) to match. **Test** names each movie and show Library folder that no Silo library holds.

People can [sign in with Silo](../users/sign-in.md#sign-in-with-silo-preview), and be linked to their Silo account. Silo also gets the [Open in Silo](#address-for-browsers) button and can [count libraries as owned](#count-libraries-as-owned).

- **Watched**: Silo's API has no list of what each account marked as watched, so HolyArrs counts the plays Silo recorded as finished. A title marked as watched by hand in Silo, without playing it to the end, does not count.
- **Profiles**: each Silo profile counts as its own watch account, so a clean-up rule's **Finished by** can pick one person on an account a household shares. The account's main profile keeps the account's name; another profile shows under its own name.

## Media servers from plugins

A plugin can connect HolyArrs to a media server it knows how to talk to. The plugin needs the **Act as a media server** access, which you allow on the **Plugins** page.

1. Install the plugin and allow its access on the **Plugins** page.
2. In **Settings > Media servers**, select **Add a media server** and pick **From a plugin** as the **Kind**.
3. Pick the **Plugin**. There is no address or key to type: the plugin talks to its server itself.
4. Select **Save**, then **Test**. You should see the server's name and version as the plugin gives them.

If no plugin is listed, none of your installed plugins can act as a media server yet; **Go to Add-ons** opens the Add-ons page.

- **Choices**: [Update it after](#update-it-after), [Paths](#paths) and [Send updates](#send-updates) work as for the other kinds. There is no address for browsers: the plugin gives the **Open in** link for each title itself, named after the server.
- **People**: the owner links people to their account on the server in **Settings > People**. There is no sign-in with a plugin's server.
- **Watched**: with **Read watch history** on, HolyArrs reads it from the plugin. If a read comes back empty, or with under half the rows the last read kept, HolyArrs keeps the old rows and the card says why, so a plugin that broke never wipes what you watched.
- **Plugin stopped**: while the plugin isn't running, the card shows **plugin not running**, updates wait, and nothing read before is lost. Start the plugin again on the **Plugins** page.

## Choices

### Update it after

Pick which changes the server hears about: **An import**, **A rename**, **A delete**. All 3 are on for a new server. A delete counts only when files left the disk.

### Paths

Fill **HolyArrs path** and **Same folder on the server** only when the two see files under different paths. If HolyArrs sees `/movies` and the server sees `/media/movies`, enter `/movies` first and `/media/movies` second. Fill both or neither.

Choose **Add a path pair** for each additional folder. For example, the same server can see `/tv-i` as `/mnt/media/i/data/tv` and `/movies-h` as `/mnt/media/h/data/movies`. Use the remove button beside a pair to drop it, then select **Save**.

HolyArrs uses the most specific matching folder, regardless of row order. A pair for `/tv/kids` takes priority over `/tv` for shows under `/tv/kids`. Neither matches `/tv-old`. Paths without a match stay as they are. Changing a pair leaves files in place.

If the card shows an error, saving a change tests the server again. HolyArrs does not ask again for folders the server refused before, so scan the library once on the server.

### Address for browsers

Jellyfin, Emby and Silo only. Enter the address people open the server at on their phone or computer, like `https://jellyfin.example.com`. Library title pages the server has then show an **Open in Jellyfin** (or **Open in Emby**, **Open in Silo**) button that opens the title in the server's web app, in a new tab. Only people who manage the Library see the button. Leave it empty for no button. Plex has no button.

### Plex labels

Plex only. Turn on **Label requested titles** and HolyArrs adds a label to every requested movie or show once it is in Plex. Use the label in Plex to filter, build a collection or share with someone.

- **Label** is the label text. It is `holyarrs` unless you type your own.
- **Also add the requester's name as a label** adds the name of each person who asked. People who were deleted are left out.
- **Label existing requested titles** labels what was requested before you turned this on. It takes a few minutes.

Labels already on a title in Plex stay.

### Plex posters and artwork

Plex only. Keeps the posters and backgrounds of movies and shows the same in Plex and HolyArrs. Pick which side wins under **Keep pictures the same**:

- **Show Plex's pictures in HolyArrs** uses the pictures you have in Plex, including your own or ones from a tool like Kometa. A metadata refresh leaves them alone.
- **Send HolyArrs' pictures to Plex** replaces the pictures in Plex, including ones you picked there.
- **Off** copies nothing. After turning it off, HolyArrs gets its own pictures back at the next refresh. Pictures already sent to Plex stay there.

HolyArrs checks every 30 minutes and copies only what changed. With more than one Plex server, pictures shown in HolyArrs come from the first one that has the title.

### Libraries HolyArrs reads

Plex only. On the server's card, select **Libraries HolyArrs reads**, switch off the libraries you want left alone, and select **Save**. Watch history, default tracks and Plex labels then skip them. With none switched off, every movie and TV library is read, new ones too.

HolyArrs keeps the load on Plex low: background jobs send a few requests at a time and slow down when Plex answers slowly. They read only what changed since last time, with a full read once a day. A play you delete in Plex can take up to a day to go here too.

### Count libraries as owned

Plex, Jellyfin, Emby and Silo, all the same way. On the server's card, select **Count libraries as owned**, switch on the movie and TV libraries to count, and select **Save**. Use it for libraries HolyArrs cannot manage: a debrid mount (zurg, Decypharr, rclone), `.strm` files, or a server on another machine.

HolyArrs reads every movie and show in those libraries, by the TMDB, TVDB and IMDb ids the server matched them to, right after you save and then every 30 minutes. HolyArrs does not need the files. Each title then:

- shows **On** and the server's name on Explore cards, title pages and search results, in place of the **Request** button,
- is not requested again: a request says it is already on the server, and **Request all** skips it,
- shows **Already on** and the server's name on Requests while an open request for it waits.

A show counts as owned as a whole for now. Asking for the whole show is turned down, but picked seasons and future seasons can still be asked for, since the server may lack them. A 4K request still goes through. People who manage the Library can still add their own copy.

#### Better copies of owned titles

For Plex, Jellyfin and Emby, HolyArrs also reads the quality the server reports, every 6 hours: resolution, HDR, video codec and audio codec. Plex names HDR only per item, so HolyArrs asks it for 4K copies only. The page of an owned title that is not in your Library shows it. When it is below good enough in your **Quality Rules**, people who manage the Library see **Better copy**. It adds the title, and only a release better than the copy on the server is downloaded. A show keeps just the episodes on the server that are below good enough, in aired order; missing episodes, ones still to air and new seasons are not downloaded unless you switch them on.

A title the server no longer has stops counting at the next read. Switching a library off, switching the server off or removing it stops counting its titles. The card shows how many movies and shows the last read found, and when.

### Playback

To see activity on a Plex, Jellyfin or Emby server, sign in as the HolyArrs owner. In **Settings > Media servers**, find **Monitor playback** and switch on each server that you want to track. Open **Playback** in the side menu or select **Playback** on the server card. If you monitor more than one server, the page opens on **All servers**; use the picker to see one. Together, the same name on two servers counts as one person.

**Now playing** shows the last streams that the server reported. **Playback history** lists recorded movie and episode plays. Pick 7, 30 or 90 days or all time, or filter by title, person, library, or UTC start date. The **Libraries** list shows plays and watch time per library, as the server names it; select one to see only its plays. The chart shows plays per day, week or month, depending on the range. The totals and playback method breakdown follow those filters. The watch time comes from the intervals that HolyArrs observed while the server reported the stream as playing. A short stream can start and end between checks. Stopping a movie or episode and picking it up again within 30 minutes, from about where it stopped, stays one play. Missing intervals appear as gaps in history.

Monitoring starts off for each connection. Turning it off stops collection and keeps the saved history. Use **Clear playback history** to erase that server's recorded plays. A stream that is still active can appear again when monitoring is on. Jellyfin and Emby do not report buffering, so only Plex shows it. For those two, **LAN** means the viewer has a private network address; a reverse proxy that the server does not know about also shows as LAN.

Open **Details** on a live card or a recorded play to see video, audio, and subtitle decisions and connection details when the server reports them. The bandwidth is the server's estimate. For Plex, HolyArrs counts observed transitions into buffering and estimates the duration between consecutive buffering samples. Brief interruptions can happen between checks.

When the selected Plex file matches a present Library file, HolyArrs shows its version. Use the connection's path map if Plex and HolyArrs see the same files under different paths. A title match still links to the Library when a file match is unavailable.

**Import from Tautulli.** If Tautulli has kept history for a Plex server, switch monitoring on for it, then select **Import from Tautulli** next to the server. Enter the address of Tautulli and its API key (in Tautulli: **Settings > Web Interface > API**). HolyArrs adds the finished movie and episode plays it does not already have, so running it again adds only new ones. The key is used for the import and is not saved. Keep the page open until it finishes; **Stop** ends it after the page being read, and running it again picks up the rest. Imported plays show the person, device, playback method and watch time, without stream details or a progress position. **Clear playback history** removes them too.

### Reach the local network

On by default, since media servers are almost always at home. Turn it off for a server on the internet. HolyArrs never calls cloud metadata addresses, whatever this says.

### Send updates

Turn it off to pause a server without removing it. The card shows **Off**.

The token or key is stored encrypted and never shown. Leave the box empty to keep it. After an address change, paste it again, so it never goes to a different server.

## ID files

Without help, a media server guesses which show or movie a folder holds from its name, and it can guess wrong: The Office (US) as the UK show, or a remake as the original. ID files tell it exactly. Turn them on in **Settings, Naming, Where files go, ID files for media servers**:

- **Plex (.plexmatch)**: each show folder gets a `.plexmatch` with the show's TMDB, IMDb and TheTVDB ids, its name and its year.
- **Jellyfin, Emby and Kodi (NFO)**: each show folder gets a `tvshow.nfo` and each movie folder a `movie.nfo` with the ids only. The server still fetches the plot, artwork and episodes itself.
- **Both**: all of these.

They are written for every title when you turn them on, then again after an import, a move, an adopt, or a change of a title's ids. Turning them off leaves the files as they are.

- A `.plexmatch` already in the folder is replaced, including the stale ones Sonarr left, unless it has the line `# holyarrs: off`.
- An NFO that HolyArrs did not write is never replaced. Delete the first comment line in one HolyArrs wrote to keep it as your own.
- Movies get no `.plexmatch`: Plex documents it for shows only. Movies sharing a folder, flat Library folders and look-only folders get no ID files.

## Check that it works

The card shows the last check or the last error. Each update also lands in [History](../downloads/history.md) as **Told the media server about it** or **Could not reach the media server**, with the reason. [Health checks](../run/health.md) lists each server and its state.

## If it does not work

| Message or symptom | Fix |
|---|---|
| "the server turned down the token" | Select **Change** and paste a new token or key |
| "the server did not answer" | Check the address and port, and that HolyArrs can reach that machine |
| "the server is on the local network, which it may not reach" | Turn on **Reach the local network** |
| "the server has no movie, TV or music library" | Add a library in Plex, then test again |
| "type the token again when the server address changes" | Paste the token again and save |
| "give both sides of the path map, or neither" | Fill both path boxes, or clear both |
| "use each HolyArrs path only once" | Two path pairs have the same HolyArrs path. Change or remove one |
| "the browser address must be an http or https link with a host" | Enter the full address with `http://` or `https://` |
| No Open in button on a title page | The server lacks that title, or its address for browsers is empty, or the server did not answer |
| A title on the server does not show as owned | The server has no TMDB, TVDB or IMDb id for it (fix the match on the server), or its library is not counted as owned, or the next read has not run yet |
| "only Plex, Jellyfin, Emby and Silo libraries can count as owned" | Kodi and Navidrome servers are only told to look again; they cannot count as owned |
| The server scans, but nothing new shows | The paths differ. Set the path pair |
| "Not found on the server" with a folder, on a Silo card | No Silo library holds that folder, or it is not on Silo's disk. If Silo sees it under another path, add a [path pair](#paths). If Silo should have it, add it to a library there |
| "Silo rejected the folder scan (HTTP 400)" in History | Open the Event and check **Folder** against the path inside Silo. If they differ, set the [path pair](#paths). A 400 can have other causes. Check the error code under **Why** if shown |
| "Another app answered" when testing Silo | The address points at Silo's Jellyfin-compatible port. Use the port of Silo's web app |
| "Key or password refused" when testing Silo | The key is scoped or not an admin's. Make a full-access key |

## For experts

<details class="ha-more"><summary>How updates are sent</summary>

HolyArrs waits 10 s and gathers every changed folder before it sends, so renaming a whole show is one update.

When a title moves to another Library folder, or its folder or album folder gets a new name, the server hears about both places: the new one counts as a rename, the old one as a delete. An old folder that is still there, because other titles share it or files stayed behind, is sent as changed, never as deleted.

A movie in a flat Library folder (no folder per title) has no folder of its own, so HolyArrs tells the server about the Library folder root. Plex scans that whole Library folder, Jellyfin refreshes the library with that folder, and Silo scans the root (also after a delete). Every change in a large flat library costs such a scan, gathered into one per 10 s batch.

| Server | What HolyArrs sends |
|---|---|
| Plex | Finds the movie, TV or music library that holds the folder and scans that folder only. If none holds it, scans every library of that type |
| Jellyfin | A refresh of each show or album in the changed folders. Movies, a new show or album, or a delete refresh only the library that holds the folder. A folder in no library refreshes every library. The root of a flat Library folder refreshes the library that has it as a folder |
| Emby | The list of created, changed or deleted folders |
| Silo | One scan per changed folder. For a deleted folder, the folder that held it; for a flat Library folder, the root itself |

A request to a server times out after 20 s, and **Test** after 30 s.

</details>

<details class="ha-more"><summary>How owned libraries are read</summary>

The **Owned titles read** job runs every 30 minutes, one whole pass per server. A server that fails keeps what its last whole pass found.

| Server | What HolyArrs reads |
|---|---|
| Plex | `/library/sections/{id}/all?includeGuids=1`, a page of 500 at a time, with the ids in each item's Guid tags (and an old agent's guid) |
| Jellyfin, Emby | `/Items?ParentId={library}&Recursive=true&Fields=ProviderIds`, a page of 500 at a time |
| Silo | `/api/v2/admin/catalog/items?library_id={library}&type=movie` (or `series`), a page of 200 at a time |

Only the ids are kept, never titles or files. Titles matched by an agent without TMDB, TVDB or IMDb ids (such as AniDB-only anime agents) do not count.

</details>

## Related

- [Library folders](folders.md)
- [Folders and hardlinks](../start/folders.md)
- [Health checks](../run/health.md)
