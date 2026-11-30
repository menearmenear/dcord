package auth

import (
	"encoding/json"
	"strings"
	"testing"
)

func fakeToken(first string) string {
	return strings.Repeat(first, 26) + "." + strings.Repeat("B", 6) + "." + strings.Repeat("C", 27)
}

func TestParseTokenValuesSingle(t *testing.T) {
	tok := fakeToken("A")
	got := parseTokenValues(tok)
	if len(got) != 1 || got[0] != tok {
		t.Fatalf("parseTokenValues(%q) = %v, want one token", tok, got)
	}
}

func TestParseTokenValuesMap(t *testing.T) {
	a, b := fakeToken("A"), fakeToken("D")
	value := `{"2":"` + b + `","1":"` + a + `"}`
	got := parseTokenValues(value)
	want := []string{a, b}
	if len(got) != len(want) {
		t.Fatalf("got %d tokens, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("token %d mismatch", i)
		}
	}
}

func TestParseTokenValuesRejectsJunk(t *testing.T) {
	for _, s := range []string{"", "not a token", `{"id":"not a token"}`, "[]"} {
		if got := parseTokenValues(s); len(got) != 0 {
			t.Errorf("parseTokenValues(%q) = %v, want none", s, got)
		}
	}
}

func TestDecodeLevelDBValue(t *testing.T) {
	if got := decodeLevelDBValue([]byte("\x01\"hello\"")); got != "hello" {
		t.Errorf("quoted UTF-8 value = %q", got)
	}
	value := `{"id":"` + fakeToken("A") + `"}`
	if got := decodeLevelDBValue(append([]byte{1}, value...)); got != value {
		t.Errorf("JSON value = %q, want %q", got, value)
	}
}

func TestLooksLikeToken(t *testing.T) {
	if !LooksLikeToken(fakeToken("A")) {
		t.Fatal("fake token should match")
	}
	for _, s := range []string{"", "abc", "a.b.c", strings.Repeat("A", 26) + ".short." + strings.Repeat("C", 27)} {
		if LooksLikeToken(s) {
			t.Errorf("LooksLikeToken(%q) = true", s)
		}
	}
}

func TestParseUserJSON(t *testing.T) {
	var u User
	if err := json.Unmarshal([]byte(`{"id":"1","username":"near","global_name":"Near"}`), &u); err != nil {
		t.Fatal(err)
	}
	if u.DisplayName() != "Near" || u.Handle() != "@near" {
		t.Fatalf("display=%q handle=%q", u.DisplayName(), u.Handle())
	}
}
