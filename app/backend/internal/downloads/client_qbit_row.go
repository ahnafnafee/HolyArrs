package downloads

// Reading single qBittorrent rows: availability, tracker trouble and seeding rules.

// avail returns the availability, nil when the client reports a negative value for none.
func (t qbitTorrent) avail() *float64 {
	if t.Avail == nil || *t.Avail < 0 {
		return nil
	}
	a := *t.Avail
	return &a
}

// problem names the tracker trouble, if any. An active torrent that has trackers but none answering counts as an announce problem.
// OtherErr is set when any one announce address failed; settleAnnounce clears it when another tracker still works.
func (t qbitTorrent) problem() string {
	switch {
	case t.TrackerErr:
		return "error"
	case t.TrackerWarn:
		return "warning"
	case t.OtherErr:
		return "announce"
	}
	switch t.State {
	case "downloading", "stalledDL", "metaDL", "forcedDL", "forcedMetaDL", "uploading", "stalledUP", "forcedUP":
		if t.Trackers > 0 && t.Tracker == "" {
			return "announce"
		}
	}
	return ""
}

// limits returns the torrent's own seeding rules, nil when the client reports none. -2 is the client's mark for "use the default".
func (t qbitTorrent) limits() *ShareLimits {
	if t.RatioLimit == nil && t.SeedLimit == nil && t.IdleLimit == nil {
		return nil
	}
	l := ShareLimits{Ratio: -2, SeedingMinutes: -2, InactiveMinutes: -2}
	if t.RatioLimit != nil {
		l.Ratio = *t.RatioLimit
	}
	if t.SeedLimit != nil {
		l.SeedingMinutes = *t.SeedLimit
	}
	if t.IdleLimit != nil {
		l.InactiveMinutes = *t.IdleLimit
	}
	switch t.ShareAction {
	case "Stop":
		l.Action = "stop"
	case "Remove":
		l.Action = "remove"
	case "RemoveWithContent":
		l.Action = "remove_files"
	case "EnableSuperSeeding":
		l.Action = "super_seed"
	}
	return &l
}
