package tui

import (
	"reflect"
	"testing"

	"github.com/ownship/cli/internal/api"
)

func TestMemberRowsShowEveryRoleAndSurviveNone(t *testing.T) {
	rows := memberRows([]api.TeamMember{
		{ID: "m1", Email: "ana@example.com", Roles: []api.RoleRef{{ID: "a", Name: "Admin"}, {ID: "b", Name: "Billing"}}},
		{ID: "m2", Email: "rui@example.com"},
	})
	if rows[0].id != "m1" || !reflect.DeepEqual(rows[0].cells, []string{"ana@example.com", "Admin, Billing"}) {
		t.Fatalf("row 0 = %+v", rows[0])
	}
	if !reflect.DeepEqual(rows[1].cells, []string{"rui@example.com", "—"}) {
		t.Fatalf("a member with no roles must render a dash, got %+v", rows[1])
	}
}

func TestRoleRowsMarkOwnerAsAll(t *testing.T) {
	rows := roleRows([]api.OrgRole{
		{ID: "r1", Name: "Owner", AllPermissions: true, MemberCount: 1},
		{ID: "r2", Name: "Ops", Permissions: []string{"machine.read", "machine.modify"}, MemberCount: 3},
	})
	if !reflect.DeepEqual(rows[0].cells, []string{"Owner", "all", "1"}) || !reflect.DeepEqual(rows[1].cells, []string{"Ops", "2", "3"}) {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestTokenRequestUsesPresetOrPermissions(t *testing.T) {
	if got := tokenRequest("ci", "read"); !reflect.DeepEqual(got, map[string]any{"name": "ci", "preset": "read"}) {
		t.Fatalf("preset: %v", got)
	}
	if got := tokenRequest("ci", "project.read, env.read"); !reflect.DeepEqual(got, map[string]any{"name": "ci", "permissions": []string{"project.read", "env.read"}}) {
		t.Fatalf("list: %v", got)
	}
}
