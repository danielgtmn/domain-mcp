//go:build live

// Live tests against the public RDAP and WHOIS servers (the tests of the
// earlier version marked "network"):
//
//	go test -tags live -run Live ./check/
package check

import (
	"context"
	"testing"
)

var live = New(Config{})

func TestLiveInvalid(t *testing.T) {
	r := live.Check(context.Background(), "not-a-domain", Options{NoCache: true})
	if r.Status != StatusInvalid || r.Available != nil {
		t.Fatalf("got %+v", r)
	}
}

func TestLiveRegisteredCom(t *testing.T) {
	r := live.Check(context.Background(), "google.com", Options{NoCache: true})
	if r.Status != StatusRegistered || r.IsAvailable() || r.Method != MethodRDAP || len(r.Nameservers) == 0 {
		t.Fatalf("got %+v", r)
	}
}

func TestLiveAvailableCom(t *testing.T) {
	r := live.Check(context.Background(), "this-domain-should-not-exist-xyz12345abcdef.com", Options{NoCache: true})
	if r.Status != StatusAvailable || !r.IsAvailable() {
		t.Fatalf("got %+v", r)
	}
}

func TestLiveDeViaOverride(t *testing.T) {
	r := live.Check(context.Background(), "denic.de", Options{NoCache: true})
	if r.Status != StatusRegistered || r.TLD == nil || *r.TLD != "de" {
		t.Fatalf("got %+v", r)
	}
}

func TestLiveWhoisFallback(t *testing.T) {
	r := live.Check(context.Background(), "eurid.eu", Options{NoCache: true})
	if r.Status != StatusRegistered || r.Method != MethodWHOIS {
		t.Fatalf("got %+v", r)
	}
}

func TestLiveBulk(t *testing.T) {
	rs := live.CheckMany(context.Background(), []string{"google.com", "this-domain-should-not-exist-xyz12345abcdef.com"}, Options{NoCache: true})
	if len(rs) != 2 || rs[0].Status != StatusRegistered || rs[1].Status != StatusAvailable {
		t.Fatalf("got %+v", rs)
	}
}

func TestLiveCache(t *testing.T) {
	a := live.Check(context.Background(), "example.com", Options{})
	b := live.Check(context.Background(), "example.com", Options{})
	if a.Status != b.Status || a.Domain != b.Domain {
		t.Fatalf("got %+v and %+v", a, b)
	}
}
