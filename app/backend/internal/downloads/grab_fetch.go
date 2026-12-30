package downloads

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

var errLinkLocal = releaseRefused{`the Release link leads to a local or blocked address; if this Source is on your home network, turn on "May reach the local network" for it`}

// errLinkOtherLocal is the refusal when the Source may already reach the local
// network: the link went to another local address than the Source's own.
var errLinkOtherLocal = releaseRefused{"the Release link went to a different address on your home network, which is not allowed: only the Source's own address may be reached there. If it is the Source's own server, save the Source with the same address its links use"}
var errMetadataLink = releaseRefused{"the address is a cloud metadata address, which HolyArrs never connects to"}

var sabMaxNZB int64 = 128 << 20

var (
	grabAllow = outbound.PublicOnly
	grabDial  func(addr string) string
)

func fetchGrabLink(ctx context.Context, raw string, limit int64, rt http.RoundTripper, localHost string) (file []byte, magnet string, err error) {
	return fetchGrabLinkHeader(ctx, raw, limit, rt, localHost, nil)
}

// fetchGrabLinkHeader is fetchGrabLink with extra request headers, such as a
// site's sign-in cookie (see sourceHeaderFor).
func fetchGrabLinkHeader(ctx context.Context, raw string, limit int64, rt http.RoundTripper, localHost string, hdr http.Header) (file []byte, magnet string, err error) {
	u, err := url.Parse(raw)
	// plugin:// only through the plugin's own transport, which refuses any other plugin.
	pluginLink := err == nil && u.Scheme == "plugin" && rt != nil
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https" && !pluginLink) {
		return nil, "", errors.New("the Release file needs an http or https address without a sign-in")
	}
	d, home := outbound.PolicyDialer(grabAllow), outbound.PolicyDialer(outbound.NotMetadata)
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		h, port, err := net.SplitHostPort(addr)
		if err == nil && metadataName(h) {
			return nil, &net.OpError{Op: "dial", Net: network, Err: outbound.ErrMetadataRefused}
		}
		if grabDial != nil {
			addr = grabDial(addr)
		}
		if localHost != "" && err == nil && strings.EqualFold(net.JoinHostPort(strings.TrimSuffix(h, "."), port), localHost) {
			return home.DialContext(ctx, network, addr)
		}
		return d.DialContext(ctx, network, addr)
	}
	proxied := rt != nil
	if rt == nil {
		rt = &http.Transport{Proxy: nil, DialContext: dial, TLSHandshakeTimeout: 10 * time.Second}
	}
	h := &http.Client{
		Timeout:   clientTimeout,
		Transport: rt,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			// Go tells the next server the address it came from, which can hold the Source's key.
			r.Header.Del("Referer")
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if strings.EqualFold(r.URL.Scheme, "magnet") {
				return http.ErrUseLastResponse
			}
			if (r.URL.Scheme != "http" && r.URL.Scheme != "https") || r.URL.User != nil {
				return errLinkLocal
			}
			if !strings.EqualFold(r.URL.Hostname(), via[0].URL.Hostname()) {
				// Go drops its own sign-in headers for another site, not a
				// site's own key header.
				for k := range hdr {
					if k != "Cookie" && k != "Authorization" && k != "User-Agent" {
						r.Header.Del(k)
					}
				}
			}
			if via[0].URL.Scheme == "https" && r.URL.Scheme != "https" {
				// Go keeps a cookie on a redirect within one site, even to plain http.
				for k := range hdr {
					r.Header.Del(k)
				}
				r.Header.Set("User-Agent", sources.UserAgent)
			}
			return nil
		},
	}
	defer h.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, "", errors.New("the Release file address is invalid")
	}
	// Sites behind Cloudflare refuse Go's default User-Agent; a proxied
	// Source's transport would add this too, but a plain one would not.
	req.Header.Set("User-Agent", sources.UserAgent)
	for k, v := range hdr {
		req.Header[k] = v
	}
	resp, err := h.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		if errors.Is(err, outbound.ErrMetadataRefused) {
			if proxied {
				return nil, "", errors.New(errMetadataLink.msg)
			}
			return nil, "", errMetadataLink
		}
		if errors.Is(err, outbound.ErrAddressRefused) || errors.Is(err, errLinkLocal) {
			refused := errLinkLocal
			if localHost != "" && errors.Is(err, outbound.ErrAddressRefused) {
				refused = errLinkOtherLocal
			}
			if proxied {
				return nil, "", errors.New(refused.msg)
			}
			return nil, "", refused
		}
		return nil, "", errors.New("the Release file could not be read from its Source")
	}
	defer resp.Body.Close()
	if loc := resp.Header.Get("Location"); resp.StatusCode >= 300 && resp.StatusCode < 400 && len(loc) >= 7 && strings.EqualFold(loc[:7], "magnet:") {
		return nil, loc, nil
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		return nil, "", releaseRefused{"the Source has no such Release file"}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, "", errors.New("the Source refused the Release file")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		return nil, "", errors.New("the Release file could not be read completely")
	}
	if len(b) == 0 || int64(len(b)) > limit {
		return nil, "", errors.New("the Release file is empty or too large")
	}
	return b, "", nil
}

// sourceHeaderFor gives hdr only when link is on the Source's own site, so a
// sign-in cookie never goes to another address, nor over plain http when the
// site is on https. Go's client also drops it on a redirect to another site.
func sourceHeaderFor(sourceURL, link string, hdr http.Header) http.Header {
	su, err1 := url.Parse(sourceURL)
	lu, err2 := url.Parse(link)
	if len(hdr) == 0 || err1 != nil || err2 != nil || su.Hostname() == "" ||
		su.Scheme == "https" && lu.Scheme != "https" ||
		!strings.EqualFold(strings.TrimSuffix(su.Hostname(), "."), strings.TrimSuffix(lu.Hostname(), ".")) {
		return nil
	}
	return hdr
}

// sourceLocalHost is the host and port a Source on the home network may be
// fetched from; other local addresses stay refused.
func sourceLocalHost(sourceURL string, allowLocal bool) string {
	su, err := url.Parse(sourceURL)
	if !allowLocal || err != nil || su.Hostname() == "" {
		return ""
	}
	port := su.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[strings.ToLower(su.Scheme)]
	}
	return net.JoinHostPort(strings.TrimSuffix(outbound.LowerASCII(su.Hostname()), "."), port)
}

// prefetchTorrent reads a torrent link without following a magnet redirect. It
// returns the magnet, or the link with the file, or the link alone if the read fails.
func prefetchTorrent(ctx context.Context, link string, allowLocal bool, localHost string) (string, []byte) {
	link, file, _ := prefetchTorrentHeader(ctx, link, allowLocal, localHost, nil)
	return link, file
}

// prefetchTorrentHeader also returns the refusal when the link leads to an
// address the Source may not reach, so the link is not handed on to be read
// with the Source's local network access.
func prefetchTorrentHeader(ctx context.Context, link string, allowLocal bool, localHost string, hdr http.Header) (string, []byte, error) {
	file, magnet, err := fetchGrabLinkHeader(ctx, link, torrentFetchMax, nil, localHost, hdr)
	// A link off the Source's own address that could not be read is not handed
	// on either: the Downloader would read it with the Source's local access.
	if err == errLinkOtherLocal || err == errLinkLocal || err == errMetadataLink || err != nil && localHost != "" && sourceLocalHost(link, true) != localHost {
		return link, nil, err
	}
	if err != nil {
		return link, nil, nil
	}
	if magnet != "" {
		if clean, _, err := safeMagnet(magnet, allowLocal); err == nil {
			return clean, nil, nil
		}
		return link, nil, nil
	}
	return link, file, nil
}

// torrentFetchMax caps a .torrent read for Transmission, Deluge, rTorrent and aria2.
const torrentFetchMax int64 = 8 << 20
