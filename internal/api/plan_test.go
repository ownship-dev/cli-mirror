package api

import "testing"

func TestLimitRowsUsePurchasedSeatsOnCrew(t *testing.T) {
	three := 3
	b := BillingState{
		Plan: "team", Seats: 7,
		Usage:  map[string]int{"projects": 2, "members": 4},
		Limits: map[string]*int{"projects": nil, "seats": nil, "domainsPerProject": &three},
	}
	byLabel := map[string]PlanLimit{}
	for _, r := range b.LimitRows() {
		byLabel[r.Label] = r
	}
	if r := byLabel["Members"]; r.Used != "4" || r.Of != "7" {
		t.Fatalf("Members = %+v", r)
	}
	if r := byLabel["Projects"]; r.Of != "unlimited" {
		t.Fatalf("Projects = %+v", r)
	}
	if r := byLabel["Custom domains / project"]; r.Used != "" || r.Of != "3" {
		t.Fatalf("domains = %+v", r)
	}
}

func TestStatusNotePrefersGrantOverPastDue(t *testing.T) {
	end := "2026-11-01T12:00:00.000Z"
	cases := []struct {
		b    BillingState
		want string
	}{
		{BillingState{Status: "active"}, ""},
		{BillingState{Status: "past_due"}, "past due, free limits apply until payment succeeds"},
		{BillingState{Status: "past_due", Grant: &PlanGrant{Plan: "pro"}}, "assigned by Ownship, no end date"},
		{BillingState{Grant: &PlanGrant{Plan: "team", ExpiresAt: &end}}, "assigned by Ownship until 2026-11-01"},
	}
	for _, c := range cases {
		if got := c.b.StatusNote(); got != c.want {
			t.Fatalf("StatusNote(%+v) = %q, want %q", c.b, got, c.want)
		}
	}
}
