package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/ownship/cli/internal/api"
)

type vmImagesView struct {
	Images []struct {
		api.VMImage
		UsedBy int `json:"usedBy"`
	} `json:"images"`
	Fetches []struct {
		ImageID    string `json:"imageId"`
		State      string `json:"state"`
		BytesDone  int64  `json:"bytesDone"`
		BytesTotal int64  `json:"bytesTotal"`
		Error      string `json:"error"`
	} `json:"fetches"`
	CanFetch bool    `json:"canFetch"`
	DirError *string `json:"dirError"`
}

var vmImageSource = map[string]string{
	"local":     "placed",
	"link":      "link",
	"catalog":   "catalogue copy",
	"available": "catalogue",
}

// machineImages lists, adds (from a link), downloads (from the catalogue) and removes the images VMs on a machine boot from.
func machineImages(client *api.Client, h *api.Machine, args []string) error {
	vals := positional(args)
	action := "list"
	if len(vals) > 0 {
		action = vals[0]
	}
	base := "/machines/" + h.ID + "/vm-images"
	switch action {
	case "list":
		var v vmImagesView
		if err := client.Get(base, &v); err != nil {
			return err
		}
		if v.DirError != nil && *v.DirError != "" {
			fmt.Fprintf(stdout, "VM image directory: %s\n", *v.DirError)
		}
		rows := make([][]string, 0, len(v.Images))
		for _, i := range v.Images {
			size, expires, sum := "-", "-", "-"
			if i.SizeBytes > 0 {
				size = fmt.Sprintf("%d MB", i.SizeBytes>>20)
			}
			if t, err := time.Parse(time.RFC3339, i.ExpiresAt); err == nil {
				expires = t.Local().Format("2006-01-02")
			}
			if len(i.Sha256) >= 12 {
				sum = i.Sha256[:12]
			}
			state := "usable"
			if !i.Usable {
				state = i.Reason
			}
			rows = append(rows, []string{i.ID, orDash(i.Label), vmImageSource[i.Source], size, expires, sum, fmt.Sprint(i.UsedBy), state})
		}
		table([]string{"IMAGE", "LABEL", "SOURCE", "SIZE", "EXPIRES", "SHA256", "VMS", "STATE"}, rows)
		for _, f := range v.Fetches {
			line := f.State
			if f.BytesTotal > 0 {
				line = fmt.Sprintf("%s %d/%d MB", f.State, f.BytesDone>>20, f.BytesTotal>>20)
			}
			if f.Error != "" {
				line += ": " + f.Error
			}
			fmt.Fprintf(stdout, "%s: %s\n", f.ImageID, line)
		}
		return nil
	case "add":
		id, sum := flagValue(args, "--id"), strings.ToLower(flagValue(args, "--sha256"))
		if id == "" || sum == "" {
			return fmt.Errorf("usage: ownship machine images <name> add --id I --sha256 H [--label L] [--family F] [--url U]")
		}
		// Prompted by default: a download link can carry a token that history would keep.
		url, err := secretValue(args, "--url", "Download link (https://…)")
		if err != nil {
			return err
		}
		family := flagValue(args, "--family")
		if family == "" {
			family = "other"
		}
		label := flagValue(args, "--label")
		if label == "" {
			label = id
		}
		body := map[string]any{"id": id, "label": label, "family": family, "url": url, "sha256": sum}
		if err := client.Post(base, body, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "The agent on %s is downloading %s; follow it with `ownship machine images %s`.\n", h.Name, id, h.Name)
		return nil
	case "download":
		if len(vals) < 2 {
			return fmt.Errorf("usage: ownship machine images <name> download <catalogue image>")
		}
		if err := client.Post(base+"/"+vals[1]+"/download", nil, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintf(stdout, "The agent on %s is downloading %s; follow it with `ownship machine images %s`.\n", h.Name, vals[1], h.Name)
		return nil
	case "rm":
		if len(vals) < 2 {
			return fmt.Errorf("usage: ownship machine images <name> rm <image> [--yes]")
		}
		if !confirm("Delete VM image "+vals[1]+" from "+h.Name+"?", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := client.Delete(base + "/" + vals[1]); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Removing.")
		return nil
	default:
		return fmt.Errorf("unknown images action %q (list | add | download | rm)", action)
	}
}

func keychainRedhat(client *api.Client, action string, args []string) error {
	switch action {
	case "list", "show":
		var v struct {
			Subscription *struct {
				OrgID     string `json:"orgId"`
				UpdatedAt string `json:"updatedAt"`
			} `json:"subscription"`
		}
		if err := client.Get("/redhat/subscription", &v); err != nil {
			return err
		}
		if v.Subscription == nil {
			fmt.Fprintln(stdout, "No Red Hat subscription. Add one: ownship keychain redhat set --org-id ID")
			return nil
		}
		fmt.Fprintf(stdout, "organization  %s\nupdated       %s\n", v.Subscription.OrgID, v.Subscription.UpdatedAt)
		return nil
	case "set", "add":
		org := flagValue(args, "--org-id")
		if org == "" {
			return fmt.Errorf("usage: ownship keychain redhat set --org-id ID [--key K]")
		}
		key, err := secretValue(args, "--key", "Activation key")
		if err != nil {
			return err
		}
		if err := client.Put("/redhat/subscription", map[string]any{"orgId": org, "activationKey": key}, nil); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Red Hat subscription saved. RHEL VMs register with it on first boot.")
		return nil
	case "rm":
		if !confirm("Remove the Red Hat subscription?", hasFlag(args, "--yes")) {
			return fmt.Errorf("aborted")
		}
		if err := client.Delete("/redhat/subscription"); err != nil {
			return roleHint(err)
		}
		fmt.Fprintln(stdout, "Removed.")
		return nil
	default:
		return fmt.Errorf("unknown redhat action %q (show | set | rm)", action)
	}
}
