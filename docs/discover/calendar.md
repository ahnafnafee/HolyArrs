---
title: Calendar
description: See when movies, shows and music in your Library come out, and follow titles.
level: Start
---

See release dates for the movies, shows and music in your Library.

Open **Calendar** in the menu (`http://your-server:6262/calendar`).

## See what is coming

1. Pick **Movies**, **TV shows**, **Music** or **All** at the top.
2. Move through the weeks with the arrows. Press **Today** to come back.
3. Press a title to open its page.

To jump to a day, press **Pick a day**. To link a month, add `?month=YYYY-MM`, for example `?month=2026-03`.

## Follow a title

Press **Follow** on its row. Press **Unfollow** to stop. Asking for a title follows it for you.

## Put it in your calendar app

Google Calendar, Apple Calendar and Thunderbird can show your Calendar and keep it up to date.

1. Open **My account** and find **Calendar link**. Press **Make link**.
2. Copy the link now. It is shown only once.
3. In your calendar app, add a calendar from a web address and paste the link.

Events cover 30 days back to 90 days ahead. An episode with a known air time shows at that time in your own time zone; everything else is an all-day event. A movie with only a cinema date is marked 🎟️. Your age limit applies to the feed too.

The link needs no password, so anyone who has it can read it. It reaches nothing else. **Make a new link** stops the old one, and **Remove link** ends it. To show one kind only, add `&titles=movies`, `&titles=shows` or `&titles=music`.

The calendar app must be able to reach your server. Google Calendar reads the link from Google's servers, so it only works with a server that is reachable from the internet.

## Choices

### Which dates

| Option | Shows |
|---|---|
| **My follows** | What you follow |
| **Everyone's follows** | What anyone on the server follows, with who. Only when the server has more than one person |
| **Whole Library** | Every date in the Library |
| **Kept up to date** | Dates of titles in the Library that are kept up to date. A show you stopped keeping up to date drops off |

If you follow nothing yet, the calendar opens on **Whole Library**.

When the owner or an admin turned on [Personal view](../users/roles.md#show-a-member-only-their-own-titles) for you, the choice is **My Stuff**: what you follow, and shows you watched in the past year. Your calendar link shows the same.

### Layout

- **Cards** or **List** sets how each day is drawn. The pick is kept in the address, so a shared link opens the same way.
- **Show month** and **Hide month** toggle the small month at the side.
- A movie shows one date: its home release, or its cinema date if that is all there is. To see another one, open the follows menu and pick **Cinema release**, **Digital release** or **Physical release** under **Movie date**; a movie without that date is left off. The pick is saved to your account, and `?date=cinema`, `digital` or `physical` in the address opens that view.
- Each row's dot means **In the Library**, **Missing** or **Coming up**.

## If it does not work

**Symptom:** "Nothing coming up."
**Cause:** your Library has no dates yet. **Fix:** add a movie, show or artist.

**Symptom:** "Nothing you follow here."
**Fix:** press **Show the Whole Library**, or follow more titles.

**Symptom:** "Calendar could not be loaded."
**Fix:** reload. If it repeats, open **Health** (`http://your-server:6262/health`).

## Related

- [Explore](explore.md)
- [Ask for a title](../requests/asking.md)
