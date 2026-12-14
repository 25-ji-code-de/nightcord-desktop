package desktop

import "testing"

func TestHelpResultsKeepChaptersAndSource(t *testing.T) {
	doc := helpDocument{Sections: []helpChapter{
		{text: "tools", Entries: []helpArticle{{ID: "a", text: "one"}, {ID: "b", text: "two"}}},
		{text: "other", Entries: []helpArticle{{ID: "c", text: "tools three"}, {ID: "d", text: "four"}}},
	}}
	shown, n := doc.results([]string{"tools"})
	if n != 3 || len(shown) != 2 || len(shown[0].Entries) != 2 || len(shown[1].Entries) != 1 || shown[1].Entries[0].ID != "c" {
		t.Fatalf("chapter and article search: %+v", shown)
	}
	shown, n = doc.results([]string{"tools", "three"})
	if n != 1 || len(shown) != 1 || shown[0].Entries[0].ID != "c" {
		t.Fatalf("multi-word search: %+v", shown)
	}
	shown, n = doc.results(nil)
	if n != 4 || len(shown) != 2 || shown[1].Entries[1].ID != "d" {
		t.Fatal("filter changed underlying catalogue")
	}
}
