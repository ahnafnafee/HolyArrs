---
title: "Share a theme"
description: Send your theme to the public HolyArrs list with the submit form or a pull request.
level: Setup
sidebar: { order: 14 }
---

Anyone can share a theme. You send two things: `theme.json` and your own pictures or video. HolyArrs makes the preview pictures for you.

## Before you send

- The theme must be yours, and the pictures and video must be your own or free to share. Say so in your submission.
- `theme.json` is at most 8 KB. Each picture is at most 512 KB, each loop at most 2 MB, and the whole pack at most 4 MB and 40 files.
- No code. A theme is settings and pictures only.
- Pick an `id` in lowercase letters, numbers and dashes, and a `version` like `1.0.0`.
- Try it in the app in light and dark.

The [AI file](https://holyarrs.com/ai/theme.md) and the [schema](https://holyarrs.com/ai/theme-schema.json) list every rule.

## The submit form

1. Keep your theme in a public GitHub repository: `theme.json` at the top and the pictures or video in a `files/` folder. Add an open licence, such as MIT or CC-BY-4.0.
2. Publish a release tagged with the same version as in `theme.json`.
3. Open [holyarrs.com/themes/submit](https://holyarrs.com/themes/submit/) and sign in with GitHub.
4. Pick the repository and the release, then select **Run check**. Fix anything it lists.
5. Select **Submit**. A pull request opens in your name.

The form sends themes with up to 10 files. For a bigger one, use a pull request.

## A pull request instead

1. Fork [HolyArrs/HolyArrs-Themes](https://github.com/HolyArrs/HolyArrs-Themes).
2. Add `themes/community/active/<id>/theme.json`, and `themes/community/active/<id>/files/` for any pictures or video. Put your GitHub name in `github`, and your name on the theme links to your profile. Put an email in `contact` if you want people to be able to write to you.
3. Open one pull request titled `Add <id> 1.0.0`.

## What happens next

- Previews are made automatically and posted on your pull request: light and dark cards, full pictures and a short loop. They use fixed sample content, so every theme is shown the same way.
- A person reviews it and may ask for changes.
- When it is merged, the theme is signed and goes live on `api.holyarrs.com/addons/themes/`. It then shows in the app and on [holyarrs.com/themes](https://holyarrs.com/themes/).
- You keep your name on the theme. To update it, send a new version.
- Follow your submissions on [My themes](https://holyarrs.com/themes/mine/).
