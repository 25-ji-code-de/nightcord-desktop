package desktop

import (
	"flag"
	"testing"
)

func TestLaunchAppearanceOverrides(t *testing.T) {
	for _, tc := range []struct {
		args             []string
		palette          string
		rounded, classic bool
	}{
		{nil, "indigo", false, true},
		{[]string{"-palette=gray"}, "gray-purple", false, true},
		{[]string{"-square=false", "-classic-members=false"}, "indigo", true, false},
	} {
		o, err := parseLaunchOptions(flag.NewFlagSet("test", flag.ContinueOnError), tc.args)
		if err != nil {
			t.Fatal(err)
		}
		a := newDesktop()
		a.paletteName, a.rounded, a.classicMembers = "indigo", false, true
		if err := o.applyPreview(a); err != nil {
			t.Fatal(err)
		}
		if a.paletteName != tc.palette || a.rounded != tc.rounded || a.classicMembers != tc.classic {
			t.Fatalf("%v: got %q rounded=%v classic=%v", tc.args, a.paletteName, a.rounded, a.classicMembers)
		}
	}
}

func TestLaunchSnapshotIsolation(t *testing.T) {
	o, err := parseLaunchOptions(flag.NewFlagSet("test", flag.ContinueOnError), []string{"-snapshot=example.png", "-data=" + t.TempDir(), "-panel=voice", "extra"})
	if err != nil {
		t.Fatal(err)
	}
	a := newDesktop()
	a.configureLaunch(o)
	if err := o.applyPreview(a); err != nil {
		t.Fatal(err)
	}
	if a.storageError != "" || a.live || !a.voiceOpen || len(a.messages) == 0 || len(o.args) != 1 || o.args[0] != "extra" {
		t.Fatal("snapshot lost offline state, read storage or lost arguments")
	}
}
