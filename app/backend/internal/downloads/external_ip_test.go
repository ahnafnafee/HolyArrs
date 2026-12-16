package downloads

import (
	"context"
	"testing"
)

func TestStatusReadsTheExternalAddresses(t *testing.T) {
	st := qbitStatus([]byte(`{"last_external_address_v4":"198.51.100.7","last_external_address_v6":"not one"}`), nil)
	if st.ExternalIPs != [2]string{"198.51.100.7", ""} {
		t.Fatalf("%q", st.ExternalIPs)
	}
}

func TestDelugeReportsItsExternalAddress(t *testing.T) {
	f := &fakeDeluge{connected: true}
	ip, err := NewDeluge(startDeluge(t, f), f.password, nil).ExternalIP(context.Background())
	if err != nil || ip != "198.51.100.7" {
		t.Fatalf("%q %v", ip, err)
	}
}
