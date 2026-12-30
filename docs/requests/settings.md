---
title: Weekly limits and Request rules
description: Set how much each person can ask for and where approved titles go.
level: Setup
---

Limit how much people ask for and set where approved titles go. Only the owner and admins change these.

Open **Settings > Requests** (`http://your-server:6262/settings/requests`).

## Set weekly limits

1. Under **Weekly limits**, set the number for movies, shows and music.
2. Save.

Each limit covers a rolling 7 days and counts one kind only. Approvers have no limit.

| Limit | Default | Range |
|---|---|---|
| Movies | 10 | 0 to 1000, 0 = no limit |
| Shows | 10 | 0 to 1000, 0 = no limit |
| Music | 10 | 0 to 1000, 0 = no limit |

## Choices

### One person's own limit

Open **Settings > People**, change the person and set their weekly asks. An empty box uses the default.

### Where approved titles go

These decide where approved titles go and which Quality Rules they get.

| Setting | What it does | Default |
|---|---|---|
| **Movie folder**, **Movie quality** | Folder and quality rules for approved movies | First movie Library folder, and that folder's quality |
| **Show folder**, **Show quality** | The same for shows | First show Library folder, and that folder's quality |
| **Music folder**, **Music quality** | The same for artists and albums | First music Library folder, and that folder's quality |
| **Search when approved** | Search as soon as a request is approved. Movies at once, shows at the next feed check | On |
| **4K copy** | Folder and Quality Rules for approved 4K requests, kept as their own copy | Same folder as other requests, and the quality named 4K |
| **Anime** | For anime movies and anime shows each: folder, quality, whether a 4K copy is added, and the 4K folder and quality | Same as other requests |

A title counts as anime when its page says so. A quality or folder the person or the approver picks wins over the anime one, and a person's own folder wins over the anime folder.

**4K copy** under **Anime** has three choices. **Same as other requests** follows the Movies and TV defaults. **Always add one** gives every new anime title a 4K copy. **Never** gives anime no 4K copy: a 4K request for anime becomes a Standard one.

### Both copies from one request

Switch on **Also keep a 4K copy** in **Settings > Libraries > Defaults for new titles** and every new movie or show gets a 1080p and a 4K Version, from a request, a Plex watchlist, an Outside list, an import, a connected Radarr or Sonarr style app, or an add by hand. A title already in the Library is not changed. This applies to everyone's requests, including people who may not request 4K. There must be a 4K quality: pick one there, or name one **4K**.

A 4K quality can also allow 1080p, so a title with no 4K release yet gets 1080p now and 4K later. That applies while the 4K copy is the only one. When another copy that takes 1080p has the same movie or episode or still wants it, the 4K copy waits for 2160p, so nothing downloads twice. A copy of another edition or in other audio languages does not count. You can still pick a 1080p release for it by hand.

### Approvals

**Approve requests automatically** has a **Movies** and a **Shows** switch per person, the owner included. Off means that person's requests of that kind wait for an approver. Music requests follow **Movies**. Titles from a Plex watchlist follow the switches of the account they came in through, so with the owner's switches off, the owner's watchlist titles wait too. The owner starts on; everyone else keeps their own setting from **People**.

### What people can ask for

These are the buttons in the **Quality** row on the request sheet, one list for movies and one for shows.

| Line | What it asks for |
|---|---|
| **Standard** | The movie or show quality above, as the title's main copy |
| **4K** | The **4K copy** above, kept as its own copy. Offered once a 4K quality is set up |
| A quality you add | Its own Quality Rules, and its own folder when you pick one. The title's main copy, or kept as its own copy when you switch that on |

Rename a line or switch off **Show to people** to hide it. Kid accounts always get the first line shown. With only one line shown, the request sheet has no Quality row.

#### Add a quality of your own

1. Under **What people can ask for**, choose **Add a quality**.
2. Name it, pick its quality, and pick a **Movie folder** or **Show folder**. **Same as other requests** keeps the request folder.
3. Switch on **Keep as its own copy** when the quality is a copy of its own beside the main one, such as a dub kept in a separate library.
4. Save.

A quality kept as its own copy works like 4K. Asked for on a title already in the Library, it adds a copy of its own in its folder, on its quality. Asked for on a new title, the title's main copy is that copy. A title counts as in the Library for it only when that copy is there, so a copy kept for one quality never answers a request for another.

A copy added by hand before you set this up counts as the quality's copy when it sits in the quality's folder on its quality.

#### Let people pick more than one

With **Let people pick more than one** on, people tap as many Quality tiles as they like, and each one becomes a request of its own. They can pick one main-copy line at most, as those share one copy, and any number of lines kept as their own copy.

## If it does not work

**Symptom:** saving fails on a limit.
**Cause:** the value is outside 0 to 1000.

**Symptom:** someone still hits a limit after you raised it.
**Cause:** they have their own limit. **Fix:** clear it in **Settings > People**.

## For experts

<details class="ha-more"><summary>How asks count</summary>

| Ask | Counts |
|---|---|
| A movie | 1 |
| A show, any number of seasons | 1 |
| An artist or album request, any number of albums | 1 |
| More seasons or albums on a waiting request | 1 more |
| Joining someone else's request | 0 |
| A declined request | 0 |

</details>

## Plex watchlists

With **Request from Plex watchlists** on, HolyArrs reads the Plex watchlist of people who signed in with Plex every few minutes and asks for what is new on it, as that person. Their weekly limits, auto-approve and age-rating limits apply like any other request. Each entry is acted on once, and taking a title off the watchlist changes nothing.

By default each person turns it on for themselves in **My account**, for movies, shows or both.

Turn on **Turn on for everyone who signs in with Plex** to read everyone's watchlist without asking them first. People who signed in another way are left out. Anyone can still turn it off for themselves in **My account**, and HolyArrs keeps their choice.

Turn on **Include Plex friends** to also read the watchlists of people you imported from Plex who never signed in to HolyArrs. HolyArrs reads them with your own Plex link, so link Plex in **Settings › Sign-in** first. Each friend's weekly limits and age-rating limits apply. The list under the switch shows each friend, when their watchlist was last read, how many titles it asked for, and any problem, such as a watchlist their Plex privacy setting hides from friends. Anyone who turns their watchlist off in **My account** is left alone.

## Related

- [Approve or decline](approving.md)
- [Ask for a title](asking.md)
