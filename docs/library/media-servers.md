---
title: Media servers
description: Connect Plex, Jellyfin or Emby so new imports, renames and deletes show up without waiting for a full scan.
level: Setup
---

Make new movies, shows and music appear in Plex, Jellyfin or Emby right after import.

HolyArrs tells the server to look at a folder again after it imports, renames or deletes files there.

## Before you start

- You can open the server's address from the machine that runs HolyArrs.
- You have a Plex token, or an API key for Jellyfin or Emby (make one in the server under Dashboard, API keys).
- You know where the server sees your media folders. In Docker, that is the path inside the server's container.

## Add a media server

1. Open **Settings > Media servers**.
2. Select **Add a media server**.
3. Enter a **Name**. Each server needs its own, up to 80 characters.
4. Pick the **Kind**: Plex, Jellyfin or Emby. You cannot change it later.
5. Enter the **Address** with `http` or `https`, such as `http://192.168.1.10:32400` for Plex or `http://192.168.1.10:8096` for Jellyfin and Emby.
6. Paste the **Plex token**, or the **API key** for Jellyfin and Emby.
7. Select **Save**, then **Test** on the new card. You should see the library names (Plex) or the server name and version (Jellyfin, Emby).

:::caution
If the server sees your files under another path, for example in another container, scans find nothing new. Set the path pair under [Paths](#paths).
:::

## Choices

### Update it after

Pick which changes the server hears about: **An import**, **A rename**, **A delete**. All 3 are on for a new server. A delete counts only when files left the disk.

### Paths

Fill **HolyArrs path** and **Same folder on the server** only when the two see files under different paths. If HolyArrs sees `/movies` and the server sees `/media/movies`, enter `/movies` first and `/media/movies` second. Fill both or neither.

### Address for browsers

Jellyfin and Emby only. Enter the address people open the server at on their phone or computer, like `https://jellyfin.example.com`. Library title pages the server has then show an **Open in Jellyfin** (or **Open in Emby**) button that opens the title in the server's web app, in a new tab. Only people who manage the Library see the button. Leave it empty for no button. Plex has no button.

### Plex labels

Plex only. Turn on **Label requested titles** and HolyArrs adds a label to every requested movie or show once it is in Plex. Use the label in Plex to filter, build a collection or share with someone.

- **Label** is the label text. It is `holyarrs` unless you type your own.
- **Also add the requester's name as a label** adds the name of each person who asked. People who were deleted are left out.
- **Label existing requested titles** labels what was requested before you turned this on. It takes a few minutes.

Labels already on a title in Plex stay.

### Count libraries as owned

Plex, Jellyfin and Emby, all three the same way. On the server's card, select **Count libraries as owned**, switch on the movie and TV libraries to count, and select **Save**. Use it for libraries HolyArrs cannot manage: a debrid mount (zurg, Decypharr, rclone), `.strm` files, or a server on another machine.

HolyArrs reads every movie and show in those libraries, by the TMDB, TVDB and IMDb ids the server matched them to, right after you save and then every 30 minutes. HolyArrs does not need the files. Each title then:

- shows **On** and the server's name on Explore cards, title pages and search results, in place of the **Request** button,
- is not requested again: a request says it is already on the server, and **Request all** skips it,
- shows **Already on** and the server's name on Requests while an open request for it waits.

A show counts as owned as a whole for now. Asking for the whole show is turned down, but picked seasons and future seasons can still be asked for, since the server may lack them. A 4K request still goes through. People who manage the Library can still add their own copy.

A title the server no longer has stops counting at the next read. Switching a library off, switching the server off or removing it stops counting its titles. The card shows how many movies and shows the last read found, and when.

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
| "the browser address must be an http or https link with a host" | Enter the full address with `http://` or `https://` |
| No Open in button on a title page | The server lacks that title, or its address for browsers is empty, or the server did not answer |
| A title on the server does not show as owned | The server has no TMDB, TVDB or IMDb id for it (fix the match on the server), or its library is not counted as owned, or the next read has not run yet |
| "only Plex, Jellyfin and Emby libraries can count as owned" | Kodi and Navidrome servers are only told to look again; they cannot count as owned |
| The server scans, but nothing new shows | The paths differ. Set the path pair |

## For experts

<details class="ha-more"><summary>How updates are sent</summary>

HolyArrs waits 10 s and gathers every changed folder before it sends, so renaming a whole show is one update.

| Server | What HolyArrs sends |
|---|---|
| Plex | Finds the movie, TV or music library that holds the folder and scans that folder only. If none holds it, scans every library of that type |
| Jellyfin | The list of created, changed or deleted folders, then one library refresh |
| Emby | The list of created, changed or deleted folders |

A request to a server times out after 20 s, and **Test** after 30 s.

</details>

<details class="ha-more"><summary>How owned libraries are read</summary>

The **Owned titles read** job runs every 30 minutes, one whole pass per server. A server that fails keeps what its last whole pass found.

| Server | What HolyArrs reads |
|---|---|
| Plex | `/library/sections/{id}/all?includeGuids=1`, a page of 500 at a time, with the ids in each item's Guid tags (and an old agent's guid) |
| Jellyfin, Emby | `/Items?ParentId={library}&Recursive=true&Fields=ProviderIds`, a page of 500 at a time |

Only the ids are kept, never titles or files. Titles matched by an agent without TMDB, TVDB or IMDb ids (such as AniDB-only anime agents) do not count.

</details>

## Related

- [Library folders](folders.md)
- [Folders and hardlinks](../start/folders.md)
- [Health checks](../run/health.md)
