package plugins

import "testing"

func TestGPUGrant(t *testing.T) {
	root := false
	was := runsAsRoot
	runsAsRoot = func() bool { return root }
	t.Cleanup(func() { runsAsRoot = was })
	for _, c := range []struct {
		env  string
		root bool
		want bool
	}{
		{"", false, false}, {"no", false, false}, {"true", false, true}, {" ON ", false, true}, {"1", false, true},
		{"true", true, false}, {"", true, false},
	} {
		t.Setenv(envGPU, c.env)
		root = c.root
		if got, why := gpuGrant(); got != c.want || (got == (why != "")) {
			t.Errorf("env %q root %t: got %t %q", c.env, c.root, got, why)
		}
	}
}
