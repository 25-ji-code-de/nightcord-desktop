package desktop

import (
	"strings"
	"testing"
)

func TestRoomInviteLinksAndParameters(t *testing.T) {
	id, secret := "r_"+strings.Repeat("a", 32), strings.Repeat("b", 64)
	for _, input := range []string{id, id + " " + secret, roomInviteLink(id, secret), accountOrigin + "/?room=" + id} {
		got, key, err := parseRoomInvite(input)
		if err != nil || got != id {
			t.Fatalf("valid invite: %v", err)
		}
		if strings.Contains(input, secret) && key != secret {
			t.Fatal("secret lost")
		}
	}
	for _, input := range []string{roomInviteLink(id, secret) + "&invite=" + secret, "https://other.invalid/?room=" + id + "#invite=" + secret, accountOrigin + "/?room=" + id + "&invite=" + secret, accountOrigin + "/?room=" + id + "#invite=", id + " bad", id + " " + secret + " extra", accountOrigin + "/?room=" + id + "&room=" + id, "https://user@nightcord.de5.net/?room=" + id} {
		if _, _, err := parseRoomInvite(input); err == nil {
			t.Fatal("invalid invitation accepted")
		}
	}
	for _, pair := range [][2]string{{"1", "1"}, {"168", "50"}, {"24", "3"}} {
		result, err := roomInviteParameters(pair[0], pair[1])
		if err != nil || result["expiresIn"] < 3600 || result["maxUses"] < 1 {
			t.Fatal("valid bounds rejected")
		}
	}
	for _, pair := range [][2]string{{"0", "1"}, {"169", "1"}, {"1", "51"}, {"1.5", "1"}, {"1", "-1"}, {"", "1"}} {
		if _, err := roomInviteParameters(pair[0], pair[1]); err == nil {
			t.Fatal("invalid invite bounds accepted")
		}
	}
}
