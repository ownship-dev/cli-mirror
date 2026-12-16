package cli

import (
	"fmt"
	"strings"

	"github.com/ownship/cli/internal/api"
)

type orgRole = api.OrgRole

func splitList(s string) []string { return api.SplitList(s) }

// tokenBody builds the POST /tokens body: an explicit permission list, or a preset that the
// server fills from the creator's own permissions.
func tokenBody(args []string) (map[string]any, error) {
	name := flagValue(args, "--name")
	if name == "" {
		return nil, fmt.Errorf("usage: ownship tokens create --name NAME [--read | --deploy | --env | --full | --permissions a,b]")
	}
	preset := flagValue(args, "--preset")
	if preset == "" {
		preset = flagValue(args, "--scope")
	}
	for _, p := range []string{"read", "deploy", "env", "full"} {
		if hasFlag(args, "--"+p) {
			preset = p
		}
	}
	perms := splitList(flagValue(args, "--permissions"))
	if preset != "" && len(perms) > 0 {
		return nil, fmt.Errorf("give either a preset or --permissions, not both")
	}
	if len(perms) > 0 {
		return map[string]any{"name": name, "permissions": perms}, nil
	}
	if preset == "" {
		preset = "full"
	}
	return map[string]any{"name": name, "preset": preset}, nil
}

func listRoles(c *api.Client) ([]orgRole, error) { return c.ListRoles() }

func resolveRoleIDs(c *api.Client, refs []string) ([]string, error) { return c.ResolveRoleIDs(refs) }

func resolveMemberID(c *api.Client, ref string) (string, error) { return c.ResolveMemberID(ref) }

// teamPerm handles the team actions that go through /team and /roles; false means not mine.
func teamPerm(c *api.Client, action string, args []string) (bool, error) {
	switch action {
	case "members":
		var members []api.TeamMember
		if err := c.Get("/team/members", &members); err != nil {
			return true, err
		}
		rows := make([][]string, 0, len(members))
		for _, m := range members {
			rows = append(rows, []string{orDash(m.Email), orDash(api.RoleNames(m.Roles)), m.ID})
		}
		table([]string{"EMAIL", "ROLES", "MEMBER ID"}, rows)
		return true, nil
	case "invite":
		email := flagValue(args, "--email")
		if email == "" {
			return true, fmt.Errorf("usage: ownship team invite --email E [--role NAME[,NAME…]]")
		}
		refs := splitList(flagValue(args, "--role"))
		if len(refs) == 0 {
			refs = []string{"Member"}
		}
		ids, err := resolveRoleIDs(c, refs)
		if err != nil {
			return true, err
		}
		if err := c.Post("/team/invitations", map[string]any{"email": email, "roleIds": ids}, nil); err != nil {
			return true, err
		}
		fmt.Fprintf(stdout, "Invitation sent to %s.\n", email)
		return true, nil
	case "remove":
		ids := positional(args)
		if len(ids) == 0 {
			return true, fmt.Errorf("usage: ownship team remove <email-or-member-id>")
		}
		id, err := resolveMemberID(c, ids[0])
		if err != nil {
			return true, err
		}
		if err := c.Delete("/team/members/" + id); err != nil {
			return true, err
		}
		fmt.Fprintln(stdout, "Removed.")
		return true, nil
	case "roles":
		ids := positional(args)
		if len(ids) < 3 || (ids[0] != "add" && ids[0] != "rm") {
			return true, fmt.Errorf("usage: ownship team roles add|rm <member-email-or-id> <role>")
		}
		memberID, err := resolveMemberID(c, ids[1])
		if err != nil {
			return true, err
		}
		roleIDs, err := resolveRoleIDs(c, ids[2:3])
		if err != nil {
			return true, err
		}
		path := "/team/members/" + memberID + "/roles/" + roleIDs[0]
		if ids[0] == "add" {
			err = c.Put(path, nil, nil)
		} else {
			err = c.Delete(path)
		}
		if err != nil {
			return true, err
		}
		fmt.Fprintln(stdout, "Roles updated.")
		return true, nil
	case "invitations":
		var invites []struct {
			ID        string   `json:"id"`
			Email     string   `json:"email"`
			RoleIDs   []string `json:"roleIds"`
			ExpiresAt string   `json:"expiresAt"`
		}
		if err := c.Get("/team/invitations", &invites); err != nil {
			return true, err
		}
		roles, _ := listRoles(c)
		nameOf := map[string]string{}
		for _, r := range roles {
			nameOf[r.ID] = r.Name
		}
		rows := make([][]string, 0, len(invites))
		for _, i := range invites {
			names := make([]string, len(i.RoleIDs))
			for k, id := range i.RoleIDs {
				names[k] = orDash(nameOf[id])
			}
			rows = append(rows, []string{i.Email, strings.Join(names, ", "), i.ExpiresAt, i.ID})
		}
		table([]string{"EMAIL", "ROLES", "EXPIRES", "ID"}, rows)
		return true, nil
	case "cancel":
		ids := positional(args)
		if len(ids) == 0 {
			return true, fmt.Errorf("usage: ownship team cancel <invitation-id>")
		}
		if err := c.Delete("/team/invitations/" + ids[0]); err != nil {
			return true, err
		}
		fmt.Fprintln(stdout, "Invitation cancelled.")
		return true, nil
	case "rename":
		name := flagValue(args, "--name")
		if name == "" {
			return true, fmt.Errorf("usage: ownship team rename --name NEW_NAME")
		}
		if err := c.Patch("/org", map[string]any{"name": name}); err != nil {
			return true, err
		}
		fmt.Fprintf(stdout, "Renamed to %s.\n", name)
		return true, nil
	case "leave":
		if !confirm("Leave this organization? You lose access to its machines and projects.", hasFlag(args, "--yes")) {
			return true, fmt.Errorf("aborted")
		}
		if err := c.Post("/team/leave", nil, nil); err != nil {
			return true, err
		}
		fmt.Fprintln(stdout, "Left. Switch with `ownship team orgs` + `ownship team switch <id>`.")
		return true, nil
	}
	return false, nil
}

// Role changes need the browser login's session; a token can still list roles.
func rolesCmd(args []string) error {
	c, _, err := sessionClient()
	if err != nil {
		if c, err = newClient(); err != nil {
			return err
		}
	}
	return rolesCmdWith(c, args)
}

func rolesCmdWith(c *api.Client, args []string) error {
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action, args = args[0], args[1:]
	}
	switch action {
	case "list":
		roles, err := listRoles(c)
		if err != nil {
			return err
		}
		rows := make([][]string, 0, len(roles))
		for _, r := range roles {
			perms := fmt.Sprint(len(r.Permissions))
			if r.AllPermissions {
				perms = "all"
			}
			rows = append(rows, []string{r.Name, perms, fmt.Sprint(r.MemberCount), r.ID})
		}
		table([]string{"NAME", "PERMISSIONS", "MEMBERS", "ID"}, rows)
		return nil
	case "create":
		name := flagValue(args, "--name")
		if name == "" {
			return fmt.Errorf("usage: ownship roles create --name N [--description D] --permissions a,b")
		}
		body := map[string]any{"name": name, "description": flagValue(args, "--description"), "permissions": splitList(flagValue(args, "--permissions"))}
		if err := c.Post("/roles", body, nil); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Role created.")
		return nil
	case "edit":
		refs := positional(args)
		if len(refs) == 0 {
			return fmt.Errorf("usage: ownship roles edit <role> [--name N] [--description D] [--permissions a,b]")
		}
		ids, err := resolveRoleIDs(c, refs[:1])
		if err != nil {
			return err
		}
		body := map[string]any{}
		if v := flagValue(args, "--name"); v != "" {
			body["name"] = v
		}
		if hasFlag(args, "--description") || strings.Contains(strings.Join(args, " "), "--description=") {
			body["description"] = flagValue(args, "--description")
		}
		if hasFlag(args, "--permissions") || strings.Contains(strings.Join(args, " "), "--permissions=") {
			body["permissions"] = splitList(flagValue(args, "--permissions"))
		}
		if len(body) == 0 {
			return fmt.Errorf("nothing to change: pass --name, --description or --permissions")
		}
		if err := c.Patch("/roles/"+ids[0], body); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Role updated.")
		return nil
	case "rm":
		refs := positional(args)
		if len(refs) == 0 {
			return fmt.Errorf("usage: ownship roles rm <role> [--yes]")
		}
		ids, err := resolveRoleIDs(c, refs[:1])
		if err != nil {
			return err
		}
		if !confirm("Delete this role? Everyone holding it loses its permissions.", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := c.Delete("/roles/" + ids[0]); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Role deleted.")
		return nil
	}
	return fmt.Errorf("unknown roles action %q (list | create | edit | rm)", action)
}

// permissionsCmd lists the catalogue and marks what the caller holds.
func permissionsCmd(args []string) error {
	c, err := newClient()
	if err != nil {
		return err
	}
	var out struct {
		Catalogue []struct {
			Key     string   `json:"key"`
			Group   string   `json:"group"`
			Label   string   `json:"label"`
			Implies []string `json:"implies"`
		} `json:"catalogue"`
		Mine []string `json:"mine"`
	}
	if err := c.Get("/org/permissions", &out); err != nil {
		return err
	}
	held := map[string]bool{}
	for _, k := range out.Mine {
		held[k] = true
	}
	onlyMine := hasFlag(args, "--mine")
	rows := [][]string{}
	for _, p := range out.Catalogue {
		if onlyMine && !held[p.Key] {
			continue
		}
		mark := " "
		if held[p.Key] {
			mark = "✓"
		}
		rows = append(rows, []string{mark, p.Key, p.Group, p.Label})
	}
	table([]string{"HELD", "PERMISSION", "GROUP", "WHAT IT ALLOWS"}, rows)
	return nil
}
