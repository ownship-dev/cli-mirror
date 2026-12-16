package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/ownship/cli/internal/api"
	"github.com/ownship/cli/internal/config"
	"golang.org/x/term"
)

const authBase = "/api/auth"

// sessionClient uses the browser login's session for session-only surfaces; --token logins
// have none.
func sessionClient() (*api.Client, *config.Credentials, error) {
	creds, err := config.LoadCredentials()
	if err != nil {
		return nil, nil, err
	}
	if creds.Session == "" {
		return nil, nil, fmt.Errorf("this needs an interactive session — run `ownship login` (browser flow), not a --token login")
	}
	return api.New(creds.API, creds.Session), creds, nil
}

// Session-only: a token can never mint another.
func tokensCmd(args []string) error {
	client, _, err := sessionClient()
	if err != nil {
		return err
	}
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "list":
		var tokens []struct {
			ID          string   `json:"id"`
			Name        string   `json:"name"`
			Permissions []string `json:"permissions"`
			LastUsedAt  string   `json:"lastUsedAt"`
		}
		if err := client.Get("/tokens", &tokens); err != nil {
			return err
		}
		rows := make([][]string, 0, len(tokens))
		for _, t := range tokens {
			rows = append(rows, []string{t.Name, fmt.Sprint(len(t.Permissions)), orDash(t.LastUsedAt), t.ID})
		}
		table([]string{"NAME", "PERMISSIONS", "LAST USED", "ID"}, rows)
		return nil
	case "create":
		body, err := tokenBody(args)
		if err != nil {
			return err
		}
		var created struct {
			Token string `json:"token"`
		}
		if err := client.Post("/tokens", body, &created); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Copy this token now — it is shown only once:")
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, "  "+created.Token)
		return nil
	case "rm":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship tokens rm <id>")
		}
		if err := client.Delete("/tokens/" + ids[0]); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Revoked.")
		return nil
	default:
		return fmt.Errorf("unknown tokens action %q (list | create | rm)", action)
	}
}

func teamCmd(args []string) error {
	client, _, err := sessionClient()
	if err != nil {
		return err
	}
	action := "members"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	if ok, err := teamPerm(client, action, args); ok {
		return err
	}
	switch action {
	case "orgs":
		var orgs []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Slug string `json:"slug"`
		}
		if err := client.Get(authBase+"/organization/list", &orgs); err != nil {
			return err
		}
		rows := make([][]string, 0, len(orgs))
		for _, o := range orgs {
			rows = append(rows, []string{o.Name, o.Slug, o.ID})
		}
		table([]string{"NAME", "SLUG", "ID"}, rows)
		return nil
	case "create":
		name := flagValue(args, "--name")
		if name == "" {
			return fmt.Errorf("usage: ownship team create --name NAME [--slug SLUG]")
		}
		body := map[string]any{"name": name}
		if s := flagValue(args, "--slug"); s != "" {
			body["slug"] = s
		} else {
			body["slug"] = strings.ToLower(strings.ReplaceAll(name, " ", "-"))
		}
		if err := client.Post(authBase+"/organization/create", body, nil); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Organization created.")
		return nil
	case "switch":
		ids := positional(args)
		if len(ids) == 0 {
			return fmt.Errorf("usage: ownship team switch <org-id>")
		}
		if err := client.Post(authBase+"/organization/set-active", map[string]any{"organizationId": ids[0]}, nil); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Active organization switched.")
		return nil
	default:
		return fmt.Errorf("unknown team action %q (members | invite | remove | roles | invitations | cancel | rename | leave | orgs | create | switch)", action)
	}
}

func accountCmd(args []string) error {
	client, _, err := sessionClient()
	if err != nil {
		return err
	}
	action := ""
	if len(args) > 0 {
		action = args[0]
		args = args[1:]
	}
	if ok, err := accountExtra(client, action, args); ok {
		return err
	}
	switch action {
	case "sessions":
		var sessions []struct {
			Token     string `json:"token"`
			UserAgent string `json:"userAgent"`
			IPAddress string `json:"ipAddress"`
			CreatedAt string `json:"createdAt"`
		}
		if err := client.Get(authBase+"/list-sessions", &sessions); err != nil {
			return err
		}
		rows := make([][]string, 0, len(sessions))
		for _, s := range sessions {
			// A live credential, so never printed.
			rows = append(rows, []string{orDash(s.IPAddress), orDash(s.UserAgent), s.CreatedAt})
		}
		table([]string{"IP", "DEVICE", "CREATED"}, rows)
		return nil
	case "password":
		cur, err := secretValue(args, "--current", "Current password")
		if err != nil {
			return err
		}
		next, err := newPassword(args)
		if err != nil {
			return err
		}
		if err := client.Post(authBase+"/change-password", map[string]any{
			"currentPassword": cur, "newPassword": next, "revokeOtherSessions": false,
		}, nil); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Password changed.")
		return nil
	case "2fa":
		return account2FA(client, args)
	default:
		return fmt.Errorf("usage: ownship account sessions | password … | 2fa enable|verify|disable")
	}
}

// Asked twice on a terminal, since a typo would lock the account out.
func newPassword(args []string) (string, error) {
	if v := flagValue(args, "--new"); v != "" {
		return v, nil
	}
	next, err := readSecret("New password")
	if err != nil || !term.IsTerminal(int(os.Stdin.Fd())) {
		return next, err
	}
	again, err := readSecret("Repeat new password")
	if err != nil {
		return "", err
	}
	if again != next {
		return "", fmt.Errorf("the passwords do not match")
	}
	return next, nil
}

func account2FA(client *api.Client, args []string) error {
	sub := ""
	if len(args) > 0 {
		sub = args[0]
		args = args[1:]
	}
	switch sub {
	case "enable":
		pw, err := secretValue(args, "--password", "Password")
		if err != nil {
			return err
		}
		var resp struct {
			TotpURI     string   `json:"totpURI"`
			BackupCodes []string `json:"backupCodes"`
		}
		if err := client.Post(authBase+"/two-factor/enable", map[string]any{"password": pw}, &resp); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Add this to your authenticator app:")
		fmt.Fprintln(stdout, "\n  "+resp.TotpURI+"\n")
		if len(resp.BackupCodes) > 0 {
			fmt.Fprintln(stdout, "Backup codes (store safely):")
			fmt.Fprintln(stdout, "  "+strings.Join(resp.BackupCodes, "  "))
		}
		fmt.Fprintln(stdout, "\nThen confirm with: ownship account 2fa verify --code 123456")
		return nil
	case "verify":
		code := flagValue(args, "--code")
		if code == "" {
			return fmt.Errorf("usage: ownship account 2fa verify --code 123456")
		}
		if err := client.Post(authBase+"/two-factor/verify-totp", map[string]any{"code": code}, nil); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Two-factor enabled.")
		return nil
	case "disable":
		pw, err := secretValue(args, "--password", "Password")
		if err != nil {
			return err
		}
		if err := client.Post(authBase+"/two-factor/disable", map[string]any{"password": pw}, nil); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Two-factor disabled.")
		return nil
	default:
		return fmt.Errorf("usage: ownship account 2fa enable|verify|disable")
	}
}
