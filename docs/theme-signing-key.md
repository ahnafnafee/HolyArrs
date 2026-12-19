# Theme signing key

A note for the maintainer on where the theme list signing key lives and who uses it.

## What the key is

HolyArrs trusts the theme list (`themes.json`) only when it is signed with a
key it pins for themes. These keys are separate from the plugin keys: a
plugin key never signs a theme list, and a theme key never signs a plugin
list. Two keys are pinned in `pinnedThemeKeys` in
`app/backend/internal/plugins/keys.go`; the same keys are in
`deploy/release/themes/keys/main.pub` and `backup.pub`, and a test checks
the main one matches.

Fingerprints:

- main: `SHA256:f5e4783f6c851e581e6264af64f6fe03d09f1622ed6848622fa27ba2720a39ab`
- backup: `SHA256:7f40ee21a03acd5a9fc8e8354b3d2ecc0b19af724b28a813f80709ed264c3fe5`

## Where the keys live

The main key lives only in the `THEME_SIGNING_KEY` secret of the
`theme-signing` environment in `HolyArrs/HolyArrs-Themes`. The environment
only runs from `main`. The key has no passphrase and no copy exists anywhere
else. It was made with one command that sends the private key straight into
the secret and writes only the public key to disk:

```sh
pluginkey keygen -plain -pipe -pub deploy/release/themes/keys/main.pub \
  | gh secret set THEME_SIGNING_KEY --env theme-signing -R HolyArrs/HolyArrs-Themes
```

`-pipe` refuses to run when its output is a terminal, so the key is never shown.

The backup key is an offline copy held by the maintainer only. It is in no
secret, repo or CI.

## Who signs

The `publish.yml` workflow in `HolyArrs/HolyArrs-Themes` writes the key to the
runner's temp folder, signs `list/themes.payload.json` into
`list/themes.json` with `pluginkey sign -kind themes`, checks the result
with the pinned main key and every pack's hash, and shreds the key, even when
a step fails. It then uploads the signed list and the packs to
`api.holyarrs.com/addons/themes/` and checks the live list. It runs after
each merge that changes a theme.

## Rotating the key

Lists signed with either pinned key are trusted. If the main key is lost or
leaks, put the backup key in the secret and sign with it; no release is
needed. Then make a new backup key, pin it in a release and keep it offline.
Deleting the themes repo deletes its secrets, so a re-created repo needs the
backup key in the secret, or a new pinned key in a release. To replace both:

1. Run the command above again (remove `keys/main.pub` first). It replaces
   the secret.
2. Put the new public keys in `pinnedThemeKeys` in
   `internal/plugins/keys.go` and in `keys/main.pub` and `keys/backup.pub`.
3. Release HolyArrs, then re-sign the list with `sign.yml`.

Installs on the older release keep trusting only the old keys until they
update, so they see no new theme list in between.
