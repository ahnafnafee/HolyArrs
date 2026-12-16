# Publishing a plugin

Plugins are not kept in this repo. Their source, catalog and publish workflows
live in [HolyArrs/HolyArrs-Plugins](https://github.com/HolyArrs/HolyArrs-Plugins):

- Our own plugins: `plugins/<id>/` there (Tailscale is `plugins/tailscale`).
- Community plugins: their authors' own repos, listed in `catalog/active/`.
- Publish and block: its `publish.yml` and `block.yml` workflows.

The steps are in [Publish plugins](dev/releasing.md#publish-plugins), what the
workflow does is in [Plugins](dev/plugins.md), and the keys are in
[the plugin signing key](plugin-signing-key.md).

## Languages

Translating your plugin is not required, but it is encouraged. Write it in English; when a plugin is listed, its catalog description is translated into every HolyArrs language for you. If you'd like, you can also translate your plugin's own text; anything left untranslated shows in English.
