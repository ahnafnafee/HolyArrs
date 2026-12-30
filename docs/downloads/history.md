---
title: History
description: See every step HolyArrs took for a title, from the ask to the media server, and set how long rows are kept.
level: Start
sidebar: { order: 4 }
---

See what HolyArrs did and why, newest first.

History lists adding a title, searches, the chosen Release, the send to a Downloader, the download, the import, renames and deletes.

## Open History

1. Open **Downloads**.
2. Open **History**.

   You should see the **Live** dot lit. New rows appear as they happen.

## Find a step

1. Type a title, a person or an Indexer in **Search**.
2. Narrow the list with the filters: **Type**, **Step**, **Who**, **Indexer** and **When**. For **When**, pick **Custom** to set **From** and **To**.
3. Press **Clear filters** to see everything again.

Search and filters live in the page address. Back works, and you can bookmark a filtered view.

### From a title's page

Each title page has a History card with its latest rows. **All … rows** (it shows the count, like **All 12 rows**) opens History for that title only. The title menu also has **All history**.

Example: to see why a movie was grabbed last night, open the movie, press **All … rows**, and read the rows for the chosen Release and the send.

## Failed this week

When something failed in the last 7 days, a line on top of History says how many, like **3 failed this week**, and why. Press **Show failed** to see the failed rows, older ones too.

**Not what the name said** counts downloads where HolyArrs turned a file down because its picture is smaller than its name said.

Example: a Release named `1080p` holds a 720p file. HolyArrs turns it down, and its row gives the reason, like `file is 720p (1280x720), the Release name said 1080p`.

- A download's import counts once, by its latest failure. If a later try was turned down for another reason, or failed another way, the download counts under that newer reason instead. When the title waits for you to choose, it can count as **Waiting for your decision**.
- A turned down download that the Downloader would not remove counts once more, as **Download failed**.
- A season pack counts once. It is **Not what the name said** when any episode of its latest import was, even if other episodes were missing or turned down for other reasons. If nothing was imported and another episode failed on the way in, like a file that could not be copied, the pack counts as **Import failed**.

## How long rows are kept

Open **Settings > General** and find the **History** card.

| Setting | Covers | Default |
|---|---|---|
| **Keep routine Events** | Searches, feed checks, refreshes, scans | 30 days |
| **Keep other Events** | Downloads, imports, better copies, problems | Forever |

Choices: Forever, 7, 14, 30, 90 or 180 days, or 1 year. Sign-ins and settings changes are kept 1 year whatever you pick.

Rows past their keep time are gone for good. Keep **Keep other Events** on Forever if you want a record of every import.

## If it does not work

**Symptom:** A step you expected is missing.
**Cause:** Routine checks that changed nothing are not listed on the page.
**Fix:** Clear the filters and search for the title.

**Symptom:** The list does not update.
**Cause:** The **Live** dot is grey, so HolyArrs is reconnecting.
**Fix:** Wait a few seconds. If it stays grey, reload the page.

## For experts

<details class="ha-more"><summary>API and cleanup</summary>

| What | Detail |
|---|---|
| Rows | `GET /api/v1/events` returns the same rows as the page |
| Filters | Full list in `http://your-server:6262/api/v1/openapi.json` |
| Cleanup | A daily job removes rows past their keep time in small batches, so the database is never locked for long |
| Removed downloads | The Downloads list leaves them out. Their download row is kept for History, retries and duplicate checks, and is not purged automatically. The torrent you add again later shows as an outside row |
| Sign-ins and settings changes | Always kept 1 year |

</details>

## Related

- [Downloaders](../downloaders/)
- [Indexers](../sources/)
- [Troubleshooting](../../help/troubleshooting/)
