---
title: Protected copies
description: Stop upgrades from replacing a movie or show file you want to keep, and add a second Version beside it.
level: Setup
---

Keep a file you like. A protected copy is never replaced by an upgrade.

## Protect this copy or Look only?

**Protect this copy** keeps one movie or episode file from being replaced. **Look only** is a [Library folder](folders.md#look-only-folders) setting that stops HolyArrs changing anything in the whole folder.

| | Look only | Protect this copy |
|---|---|---|
| Covers | Every file in one Library folder | One movie or episode file |
| Where you set it | **Settings > Libraries > Folders** | The title page |
| Downloads | Nothing is downloaded into the folder | Nothing replaces this file. Other episodes and Versions still download. |
| Upgrades | None | None for this file |
| **Rename files** | Never renamed | Still renamed |
| Moving the title to another folder | Never moved out or in | Still moves |
| New subtitle files | Never added | Still added |
| Deleting the title with its files | Files stay on disk | The title is kept unless you confirm protected copies separately |
| Deleting that one file | Never | Remove protection first |

If HolyArrs must not touch the files at all, such as files another app manages, use **Look only**. If HolyArrs may organise the file but must keep this exact copy, use **Protect this copy**.

## Protect a copy

1. Open the title page.
2. Go to **Copies**.
3. In the Version's group, select **Protect this copy**. You should see a **Protected** badge.

Protection survives restarts and rescans, even while the file is missing for a while. HolyArrs checks it again before using a search result and before an import places a file, so a search or download already queued cannot replace it.

## Keep a copy and add another Version

Use this for a second copy beside this one, such as 4K next to HD.

1. Select **Keep this copy and add another Version**.
2. Choose a label, a Library folder and Quality Rules. Add an edition and audio languages if you want.
3. Select **Protect and add Version**.

Both happen in one step. If it fails, nothing changes. It does not start a download or copy the file into the new Version.

## Stop one copy

Use this to drop one copy, such as 4K, and leave the others as they are.

1. Open the title page.
2. Open the actions menu of the copy (the Version).
3. Choose **Stop** to keep its files, or **Stop and delete its files**.

A stopped copy is no longer searched for, and on a show the episodes you had kept on their own in it are stopped too. Deleted files go to **Recently deleted**, where you can restore them. Restoring does not turn the copy back on: choose **Keep up to date** in the same menu for that. Protected copies, look-only folders and files HolyArrs only found are never deleted. Wait for a download of that copy to finish, or stop it, before you delete its files.

## Keep only some things

To allow upgrades but not lose something, such as Atmos or Dolby Vision, add it to **Keep** in **Settings > Quality Rules**. A file that has it is only replaced by a release that has it too. You can still pick another release by hand.

## Remove protection

1. In the copy's group, tick the confirm box.
2. Select **Remove protection**.

## What happens on delete

- Removing a title or a movie series skips protected titles and keeps them.
- Removing files by hand can include protected copies if you confirm that separately. Only files HolyArrs imported or took over go to the holding folder; others stay put.
- When that move works, protection is cleared and holding cleanup can remove the file later. When it fails, the copy stays protected.
- Holding cleanup skips protected files.

## If it does not work

**Symptom:** **Remove protection** is greyed out.
**Fix:** Tick the confirm box first.

**Symptom:** A protected file changed anyway.
**Cause:** Protection covers what HolyArrs does. Another program or a person on the disk can still change it.

**Symptom:** The **Video codecs** page will not let you tick a copy.
**Cause:** Protected copies cannot be searched again. See [Codecs and media inspection](codecs-inspection.md).

## For experts

<details class="ha-more"><summary>Edge cases</summary>

- A show file that covers several episodes cannot be partly replaced by a season pack while protected.
- Protection does not change other titles, Versions or Quality Rules.

</details>

## Related

- [Codecs and media inspection](codecs-inspection.md)
- [Library folders](folders.md)
