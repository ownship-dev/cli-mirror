package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

type seen struct{ method, path, body string }

// recorder answers from a path->JSON map and logs every request.
func recorder(t *testing.T, answers map[string]string) (*seen, func(w http.ResponseWriter, r *http.Request)) {
	t.Helper()
	last := &seen{}
	return last, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*last = seen{r.Method, r.URL.Path, string(b)}
		if a, ok := answers[r.Method+" "+r.URL.Path]; ok {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(a))
			return
		}
		_, _ = w.Write([]byte("{}"))
	}
}

const rolesJSON = `[{"id":"r-owner","name":"Owner","permissions":[],"allPermissions":true,"memberCount":1},
{"id":"r-member","name":"Member","permissions":["project.read"],"allPermissions":false,"memberCount":2}]`
const membersJSON = `[{"id":"m1","userId":"u1","name":"Ana","email":"ana@example.com","roles":[{"id":"r-member","name":"Member"}]},
{"id":"m2","userId":"u2","name":"Rui","email":"rui@example.com","roles":[]}]`

func TestTokenBody(t *testing.T) {
	cases := []struct {
		args []string
		want map[string]any
		err  string
	}{
		{[]string{"--name", "ci", "--read"}, map[string]any{"name": "ci", "preset": "read"}, ""},
		{[]string{"--name", "ci", "--scope", "deploy"}, map[string]any{"name": "ci", "preset": "deploy"}, ""},
		{[]string{"--name", "ci"}, map[string]any{"name": "ci", "preset": "full"}, ""},
		{[]string{"--name", "ci", "--permissions", "project.read, deployment.create"}, map[string]any{"name": "ci", "permissions": []string{"project.read", "deployment.create"}}, ""},
		{[]string{"--name", "ci", "--read", "--permissions", "project.read"}, nil, "either"},
		{[]string{"--permissions", "project.read"}, nil, "usage"},
	}
	for _, c := range cases {
		got, err := tokenBody(c.args)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Fatalf("%v: err = %v, want %q", c.args, err, c.err)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%v: got %v, %v want %v", c.args, got, err, c.want)
		}
	}
}

func TestResolveRoleIDsByNameAndID(t *testing.T) {
	_, h := recorder(t, map[string]string{"GET /roles": rolesJSON})
	c := withServerHandler(t, h)
	ids, err := resolveRoleIDs(c, []string{"member", "r-owner"})
	if err != nil || !reflect.DeepEqual(ids, []string{"r-member", "r-owner"}) {
		t.Fatalf("ids = %v, %v", ids, err)
	}
	if _, err := resolveRoleIDs(c, []string{"ghost"}); err == nil || !strings.Contains(err.Error(), "Owner, Member") {
		t.Fatalf("unknown role must list the real ones, got %v", err)
	}
}

func TestTeamInviteSendsRoleIDs(t *testing.T) {
	last, h := recorder(t, map[string]string{"GET /roles": rolesJSON})
	c := withServerHandler(t, h)
	if ok, err := teamPerm(c, "invite", []string{"--email", "x@example.com", "--role", "Member,Owner"}); !ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(last.body), &body)
	if last.method != "POST" || last.path != "/team/invitations" || body["email"] != "x@example.com" {
		t.Fatalf("sent %+v", last)
	}
	if !reflect.DeepEqual(body["roleIds"], []any{"r-member", "r-owner"}) {
		t.Fatalf("roleIds = %v", body["roleIds"])
	}
}

func TestTeamRolesAddFindsMemberByEmail(t *testing.T) {
	last, h := recorder(t, map[string]string{"GET /roles": rolesJSON, "GET /team/members": membersJSON})
	c := withServerHandler(t, h)
	if ok, err := teamPerm(c, "roles", []string{"add", "rui@example.com", "Member"}); !ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if last.method != "PUT" || last.path != "/team/members/m2/roles/r-member" {
		t.Fatalf("sent %+v", last)
	}
	if ok, err := teamPerm(c, "roles", []string{"rm", "m1", "r-member"}); !ok || err != nil || last.method != "DELETE" || last.path != "/team/members/m1/roles/r-member" {
		t.Fatalf("rm: ok=%v err=%v sent %+v", ok, err, last)
	}
}

func TestTeamMembersPrintsAMemberWithNoRoles(t *testing.T) {
	_, h := recorder(t, map[string]string{"GET /team/members": membersJSON})
	if ok, err := teamPerm(withServerHandler(t, h), "members", nil); !ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestTeamRenameAndLeaveUseTheTeamEndpoints(t *testing.T) {
	last, h := recorder(t, nil)
	c := withServerHandler(t, h)
	if ok, err := teamPerm(c, "rename", []string{"--name", "New"}); !ok || err != nil || last.method != "PATCH" || last.path != "/org" || !strings.Contains(last.body, `"name":"New"`) {
		t.Fatalf("rename: ok=%v err=%v sent %+v", ok, err, last)
	}
	if ok, err := teamPerm(c, "leave", []string{"--yes"}); !ok || err != nil || last.method != "POST" || last.path != "/team/leave" {
		t.Fatalf("leave: ok=%v err=%v sent %+v", ok, err, last)
	}
}

func TestRolesCreateAndRefusalMessage(t *testing.T) {
	last, h := recorder(t, nil)
	c := withServerHandler(t, h)
	if err := rolesCmdWith(c, []string{"create", "--name", "Ops", "--permissions", "machine.read,machine.modify"}); err != nil {
		t.Fatal(err)
	}
	if last.method != "POST" || last.path != "/roles" || !strings.Contains(last.body, `"permissions":["machine.read","machine.modify"]`) {
		t.Fatalf("sent %+v", last)
	}
	deny := withServerHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"FORBIDDEN","message":"you cannot grant permissions you do not hold: billing.modify"}`))
	})
	err := rolesCmdWith(deny, []string{"create", "--name", "Bad", "--permissions", "billing.modify"})
	if err == nil || !strings.Contains(err.Error(), "billing.modify") {
		t.Fatalf("refusal must name the permission, got %v", err)
	}
}
