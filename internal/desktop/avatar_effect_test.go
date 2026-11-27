package desktop

import (
	"fmt"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestOfflineAvatarColorAndAlpha(t *testing.T) {
	// Expectations computed from the CSS filter matrix followed by source-over;
	// detect opacity being applied twice, or compositing the photo over itself.
	for _, scale := range []float32{1, 1.5, 2} {
		for _, tc := range []struct {
			name   string
			source color.NRGBA
			want   color.NRGBA
		}{
			{"red", color.NRGBA{255, 0, 0, 255}, color.NRGBA{84, 23, 34, 255}},
			{"green", color.NRGBA{0, 255, 0, 255}, color.NRGBA{55, 109, 63, 255}},
			{"blue", color.NRGBA{0, 0, 255, 255}, color.NRGBA{18, 15, 84, 255}},
			{"translucent-red", color.NRGBA{255, 0, 0, 128}, color.NRGBA{55, 22, 37, 255}},
			{"transparent", color.NRGBA{255, 0, 0, 0}, color.NRGBA{26, 20, 40, 255}},
			{"white", color.NRGBA{255, 255, 255, 255}, color.NRGBA{129, 126, 137, 255}},
		} {
			t.Run(fmt.Sprintf("%s-%g", tc.name, scale), func(t *testing.T) {
				img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
				for y := 0; y < 8; y++ {
					for x := 0; x < 8; x++ {
						img.SetNRGBA(x, y, tc.source)
					}
				}
				bitmap := ui.NewBitmap(img)
				tt := ui.NewTester(func(c *ui.Context) {
					ui.Box(c).Fill().Background(ui.RGB(26, 20, 40)).Children(func() {
						ui.Box(c).Size(32, 32).Effect(offlineAvatarEffect).Opacity(.45).Children(func() { ui.Image(c, bitmap).Size(32, 32).Radius(16) })
					})
				}, 48, 48)
				tt.SetScale(scale)
				got := color.NRGBAModel.Convert(tt.Image().At(int(16*scale), int(16*scale))).(color.NRGBA)
				for i, pair := range [][2]uint8{{got.R, tc.want.R}, {got.G, tc.want.G}, {got.B, tc.want.B}, {got.A, tc.want.A}} {
					if d := int(pair[0]) - int(pair[1]); d < -2 || d > 2 {
						t.Fatalf("channel %d: got=%v want=%v", i, got, tc.want)
					}
				}
				if got := color.NRGBAModel.Convert(tt.Image().At(0, 0)).(color.NRGBA); got != (color.NRGBA{26, 20, 40, 255}) {
					t.Fatal("transparent corner changed", got)
				}
			})
		}
	}
}

func TestOfflineAvatarPresenceAndProfile(t *testing.T) {
	a := navigationFixture()
	defer a.closeAccountFeatures()
	tt := ui.NewTester(a.view, 1200, 540)
	tt.Advance(250 * time.Millisecond)
	row, _ := tt.Find("成员 Amia")
	x, y := int(row.X+12), int(row.Y+row.H/2)
	offline := tt.Image().At(x, y)
	click(t, tt, "成员 Amia")
	if !a.profileOpen || a.profile.name != "Amia" {
		t.Fatal("effect changed profile hit testing")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(250 * time.Millisecond)
	a.members = append(a.members, a.knownMembers[len(a.knownMembers)-1])
	tt.Move(1199, 539)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	row, _ = tt.Find("成员 Amia")
	online := tt.Image().At(int(row.X+12), int(row.Y+row.H/2))
	if online == offline {
		t.Fatal("online avatar retained offline effect")
	}
}
