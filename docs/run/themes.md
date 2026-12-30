---
title: "Themes"
description: Browse, install, apply, customize and remove HolyArrs themes, set a server default, and pick your own look in Settings.
level: Setup
sidebar: { order: 14 }
---

Themes change how HolyArrs looks: colours, fonts, backgrounds and a little motion. A theme is a small file of settings and pictures. It has no code and can't run anything.

## Before you start

- Themes live under **Add-ons** > **Themes** in the menu.
- Every theme in the list is reviewed before it goes live, and is signed by HolyArrs. You can see the full list, with previews, on [holyarrs.com/themes](https://holyarrs.com/themes/).
- Installing a theme never changes your library, requests or settings. Remove it and HolyArrs looks as it did before.

## Install and apply a theme

1. Open **Add-ons** > **Themes**.
2. Browse the list. Each card shows a light and a dark preview. A theme you have not installed still shows its real look: HolyArrs fetches it for the preview without installing it.
3. Select **Install** on the theme you like.
4. Select **Apply**. The whole app changes straight away.

## Customize it

Select **Customize** on an installed theme. The **Customize theme** window lets you change its colours, fonts, background and effects for yourself. Your changes are saved on top of the theme. The theme itself stays as it was published. To write a theme of your own from scratch, see [Make a theme](/run/make-a-theme/).

## Remove a theme

Select **Remove** on the theme. HolyArrs goes back to the look it had before. If you were using it, you are switched to the server default, or to the built-in look when there is none.

## One look for everyone, or your own

- **Server default.** The owner or an admin sets **Default theme** under **Settings** > **Look & Language**, in the section **For everyone on this server**. HolyArrs confirms with "Default theme saved". The sign-in page uses it too, so people see it before they sign in.
- **Your own.** Each person can pick their own under **Settings** > **Look & Language**. Installed themes are listed under **Installed**. That choice wins over the server default, for that person only.

## Troubleshooting

| Problem | Fix |
|---|---|
| The list is empty or won't load | HolyArrs needs to reach `api.holyarrs.com/addons/themes/`. See [Outside addresses](/run/outside-hosts/). |
| A theme looks different in dark and light | That's normal. Each theme has a look for both. Check **Settings** > **Look & Language** for which one you use. |
| I changed my mind about a theme | Select **Apply** on another one, or **Remove** it. |

## Next

- [Make a theme](/run/make-a-theme/)
- [Share a theme with everyone](/dev/share-a-theme/)

## Custom CSS

The owner or an admin can add extra styles in **Settings > Look & Language > Custom CSS**. They apply to every page and person, sign-in included, and are off by default. An update may change pages and break them. If your styles hide what you need, start HolyArrs in safe mode, which leaves them off, and switch Custom CSS off.
