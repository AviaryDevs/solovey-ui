//go:build linux && !minimal && !without_zapret

package privilegedbroker

import (
	"strings"
	"testing"
)

func TestZapretTUNReservationIdentity(t *testing.T) {
	revision := strings.Repeat("a", 64)
	alias := zapretTUNAliasPrefix + revision
	for _, test := range []struct {
		name     string
		active   string
		retained bool
		want     bool
	}{
		{name: "active generation", active: revision, want: true},
		{name: "retained owner verification available", retained: true, want: true},
		{name: "alias alone"},
		{name: "different active generation", active: strings.Repeat("b", 64), retained: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := matchesZapretTUNAlias(alias, test.active, test.retained); got != test.want {
				t.Fatalf("reservation admitted=%t, want %t", got, test.want)
			}
		})
	}
	for _, foreign := range []string{"other:" + revision, zapretTUNAliasPrefix + "not-a-digest"} {
		if matchesZapretTUNAlias(foreign, "", true) {
			t.Fatal("foreign reservation admitted")
		}
	}
}
