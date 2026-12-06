package desktop

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMainResourceURLOracle(t *testing.T) {
	raw, err := os.ReadFile("testdata/resource-urls.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Reference string
		Cases     []struct{ Source, Kind, Expected string }
	}
	if err = json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Reference != "21b13ec14292c7ada34e30b6c53932bc8dbbd69d" || len(fixture.Cases) < 200 {
		t.Fatal("wrong main resources reference")
	}
	for _, c := range fixture.Cases {
		if actual := safeResource(c.Source, c.Kind); actual != c.Expected {
			t.Errorf("%+v: got %q", c, actual)
		}
	}
}
func TestResourceWhitespaceDoesNotModifyMessage(t *testing.T) {
	id := "79cf470e-6329-4332-b58f-56977f4979d3"
	broken := id[:24] + "%20" + id[24:]
	for _, body := range []string{"[img:" + broken + "]", "<$SEKAI:Image:w=3024;h=4032:" + broken + ">", "<$SEKAI:Stamp:custom=true:" + broken + ">"} {
		parts := sekaiParts(body)
		if len(parts) != 1 || parts[0].raw != body || parts[0].text != broken {
			t.Fatal("resource repair changed message", parts)
		}
		source := safeResource(parts[0].text, parts[0].kind)
		if source != defaultMediaBase+"/images/"+id && source != defaultMediaBase+"/stickers/"+id {
			t.Fatal("broken UUID not resolved", source)
		}
	}
}
func TestResourcePreviewUsesExistingLocalOriginalOffline(t *testing.T) {
	originalFixture(t, func(_ http.ResponseWriter, _ *http.Request) { t.Error("offline local image requested network") })
	for _, kind := range []string{"images", "stickers"} {
		t.Run(kind, func(t *testing.T) {
			a := mediaLibraryFixture(t)
			defer a.clearImageMedia()
			source := defaultMediaBase + "/" + kind + "/" + originalFixtureID
			entry := localMediaEntry{Name: "离线原图", URL: source, Token: "[sticker:" + source + "]"}
			if err := a.localMedia.store(testMediaPNG(), entry); err != nil {
				t.Fatal(err)
			}
			var failure error
			var picture ui.ImageSource
			tt := ui.NewTester(func(c *ui.Context) {
				picture, failure = a.localOrNetworkImage(c, mediaURL(source, "", 480, false), 512)
			}, 320, 200)
			tt.Frame()
			if failure != nil || picture == nil {
				t.Fatal("cached original not used for sticker preview", failure)
			}
			a.openImage(source, false)
			viewer := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			waitForImage(t, viewer, "查看中的图片")
			click(t, viewer, "查看原图")
			viewer.Frame()
			if !a.imageView.media.loadedOriginal || a.imageView.width != 240 {
				t.Fatal("cached original not used offline")
			}
			if a.localMedia.entries[0].URL != source || a.localMedia.entries[0].Token != entry.Token {
				t.Fatal("preview changed local send identity")
			}
		})
	}
}

func TestResourceLocalOriginalDoesNotCrossSignatures(t *testing.T) {
	for _, sample := range []struct {
		stored, requested string
		matches           bool
	}{
		{originalFixtureURL, mediaURL(originalFixtureURL, "", 960, false), true},
		{originalFixtureURL + "?token=one", mediaURL(originalFixtureURL+"?token=two", "", 960, false), false},
		{originalFixtureURL + "?token=one", mediaURL(originalFixtureURL+"?token=one", "", 960, false), true},
		{"https://external.invalid/a.png", "https://external.invalid/a.png?preview=1&w=960", false},
		{defaultMediaBase + "/files/" + originalFixtureID, defaultMediaBase + "/files/" + originalFixtureID + "?preview=1&w=960", false},
		{originalFixtureURL, defaultMediaBase + "/stickers/" + originalFixtureID + "?preview=1&w=480", false},
	} {
		if got := sameImageResource(sample.stored, sample.requested); got != sample.matches {
			t.Fatal("local original matched wrong resource", sample, got)
		}
	}
}
