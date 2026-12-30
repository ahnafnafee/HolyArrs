import { redirect } from '@sveltejs/kit';
import { resolve } from '$app/paths';

// Plugins became Add-ons (1.4.0): old links and bookmarks (/plugins, /plugins#<id>, /plugins/<id>/<page>) open the same place there.
// A full page load gets the same redirect from the server (core/webserver/static.go), and the browser keeps the #<id> across it.
// A load cannot read the part after #, so links in the app that need one point at /add-ons directly.
export function load({ params, url }: { params: { rest: string }; url: URL }) {
	redirect(308, resolve('/add-ons') + (params.rest ? `/${params.rest}` : '') + url.search);
}
