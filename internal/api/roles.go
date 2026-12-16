package api

import (
	"fmt"
	"strings"
)

// OrgRole is a custom role of the active organization.
type OrgRole struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Permissions    []string `json:"permissions"`
	AllPermissions bool     `json:"allPermissions"`
	MemberCount    int      `json:"memberCount"`
}

type RoleRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type TeamMember struct {
	ID     string    `json:"id"`
	UserID string    `json:"userId"`
	Name   string    `json:"name"`
	Email  string    `json:"email"`
	Roles  []RoleRef `json:"roles"`
}

func SplitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (c *Client) ListRoles() ([]OrgRole, error) {
	var roles []OrgRole
	return roles, c.Get("/roles", &roles)
}

// ResolveRoleIDs accepts role ids or names, case-insensitively.
func (c *Client) ResolveRoleIDs(refs []string) ([]string, error) {
	roles, err := c.ListRoles()
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(refs))
	for _, ref := range refs {
		id := ""
		for _, r := range roles {
			if r.ID == ref || strings.EqualFold(r.Name, ref) {
				id = r.ID
				break
			}
		}
		if id == "" {
			names := make([]string, len(roles))
			for i, r := range roles {
				names[i] = r.Name
			}
			return nil, fmt.Errorf("no role %q — roles here: %s", ref, strings.Join(names, ", "))
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// ResolveMemberID accepts a member id, a user id or an email.
func (c *Client) ResolveMemberID(ref string) (string, error) {
	var members []TeamMember
	if err := c.Get("/team/members", &members); err != nil {
		return "", err
	}
	for _, m := range members {
		if m.ID == ref || m.UserID == ref || strings.EqualFold(m.Email, ref) {
			return m.ID, nil
		}
	}
	return "", fmt.Errorf("no member %q (see `ownship team members`)", ref)
}

// RoleNames joins role names for a table cell.
func RoleNames(refs []RoleRef) string {
	names := make([]string, len(refs))
	for i, r := range refs {
		names[i] = r.Name
	}
	return strings.Join(names, ", ")
}
