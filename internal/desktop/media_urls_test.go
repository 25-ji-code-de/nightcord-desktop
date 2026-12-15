package desktop

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/25-ji-code-de/nightcord-desktop/internal/mediaurl"
)

func TestMainMediaURLOracle(t *testing.T) {
	raw, err := os.ReadFile("testdata/media-urls.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Reference string
		Cases     []struct {
			Source, Base, Expected string
			Width                  int
			Original               bool
		}
	}
	if err = json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Reference != "21b13ec14292c7ada34e30b6c53932bc8dbbd69d" || len(fixture.Cases) < 200 {
		t.Fatal("wrong main oracle")
	}
	for _, c := range fixture.Cases {
		if actual := mediaurl.Resolve(c.Source, c.Base, c.Width, c.Original); actual != c.Expected {
			t.Errorf("%+v: got %s", c, actual)
		}
	}
}
