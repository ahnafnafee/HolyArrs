package downloads

import (
	"context"
	"net/netip"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// ExternalIP is the public address one torrent client says it has.
type ExternalIP struct {
	Name string   `json:"name"`
	IPs  []string `json:"ips"`
}

// externalIPReader is a torrent client that reports the address peers see
// (Deluge 2's core.get_external_ip). qBittorrent reports it in its status.
type externalIPReader interface {
	ExternalIP(ctx context.Context) (string, error)
}

// ExternalIP asks Deluge for the address libtorrent last learnt from peers
// ("" until it has one).
func (d *Deluge) ExternalIP(ctx context.Context) (string, error) {
	var ip string
	err := d.read(ctx, "core.get_external_ip", []any{}, &ip)
	return ip, err
}

// canReport says the client kind can report its public address.
func canReport(adapter string) bool { return adapter == "qbittorrent" || adapter == "deluge" }

// ExternalIPs lists the torrent clients that can report their public address
// (qBittorrent 5.1+, Deluge 2), each with the address it reports, empty while
// it does not know one or cannot be reached.
func (a *Web) ExternalIPs(ctx context.Context) ([]ExternalIP, error) {
	views, err := a.eachClient(ctx, func(d domain.Downloader, e Engine, v *ClientView) error {
		if !canReport(d.Adapter) {
			return nil
		}
		if ro, ok := e.(*roCore); ok {
			e = ro.inner
		}
		if r, ok := e.(externalIPReader); ok {
			ip, err := r.ExternalIP(ctx)
			if err != nil {
				return err
			}
			v.Status = &ClientStatus{}
			if a, err := netip.ParseAddr(ip); err == nil {
				v.Status.ExternalIPs[0] = a.Unmap().String()
			}
			return nil
		}
		return asController(e, func(c Controller) error {
			if a.DLSync != nil {
				if st, ok := a.DLSync.ClientStatus(d.ID); ok {
					v.Status = &st
					return nil
				}
			}
			st, err := c.Status(ctx)
			if err == nil {
				v.Status = &st
			}
			return err
		})
	})
	if err != nil {
		return nil, err
	}
	out := []ExternalIP{}
	for _, v := range views {
		if !canReport(v.Kind) {
			continue
		}
		x := ExternalIP{Name: v.Name, IPs: []string{}}
		if v.Status != nil {
			for _, ip := range v.Status.ExternalIPs {
				if ip != "" {
					x.IPs = append(x.IPs, ip)
				}
			}
		}
		out = append(out, x)
	}
	return out, nil
}
