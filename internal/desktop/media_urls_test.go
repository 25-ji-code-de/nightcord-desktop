package desktop

import (
	"encoding/json"
	"os"
	"testing"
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
	if fixture.Reference != "7883ba7640452e166f7f71ddbeb5aa08421f9fb7" || len(fixture.Cases) < 200 {
		t.Fatal("wrong main oracle")
	}
	for _, c := range fixture.Cases {
		if actual := mediaURL(c.Source, c.Base, c.Width, c.Original); actual != c.Expected {
			t.Errorf("%+v: got %s", c, actual)
		}
	}
}
