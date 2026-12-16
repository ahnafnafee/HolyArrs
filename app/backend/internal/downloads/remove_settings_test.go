package downloads

import (
	"encoding/json"
	"testing"
)

// The Remove dialog's two questions start from Remove it and Block it and
// search again; old saved switches still read the same way; the wait rule saves.
func TestRemoveAndWaitSettings(t *testing.T) {
	t.Parallel()
	srv, _ := dlServer(t)
	url := srv.URL + "/api/v1/settings/downloaders"
	var st DownloaderSettings
	_ = json.Unmarshal(do(t, "GET", url, "", 200), &st)
	if st.RemoveInClient != "remove" || st.RemoveRelease != "search" || *st.PreferKind != "either" || *st.WaitOtherMinutes != 0 {
		t.Fatalf("defaults %+v", st)
	}
	// An old save: files kept, no turn down.
	_ = json.Unmarshal(do(t, "PUT", url, `{"stalled_after_hours":6,"stalled_act_hours":24,"grab_spacing_seconds":2,"remove_delete_files":false,"remove_turn_down":false}`, 200), &st)
	if st.RemoveInClient != "leave" || st.RemoveRelease != "keep" {
		t.Fatalf("old save %+v", st)
	}
	_ = json.Unmarshal(do(t, "PUT", url, `{"stalled_after_hours":6,"stalled_act_hours":24,"grab_spacing_seconds":2,"remove_in_client":"remove","remove_release":"block","prefer_kind":"usenet","wait_other_minutes":60}`, 200), &st)
	if st.RemoveInClient != "remove" || st.RemoveRelease != "block" || !st.RemoveTurnDown || st.RemoveSearchAgain || *st.PreferKind != "usenet" || *st.WaitOtherMinutes != 60 {
		t.Fatalf("saved %+v", st)
	}
	do(t, "PUT", url, `{"stalled_after_hours":6,"stalled_act_hours":24,"grab_spacing_seconds":2,"remove_in_client":"category"}`, 400)
	do(t, "PUT", url, `{"stalled_after_hours":6,"stalled_act_hours":24,"grab_spacing_seconds":2,"wait_other_minutes":-1}`, 400)
}
