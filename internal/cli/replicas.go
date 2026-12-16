package cli

import (
	"fmt"
	"strconv"
	"strings"
)

type replicaState struct {
	PrimaryMachineID string `json:"primaryMachineId"`
	Strategy         string `json:"strategy"`
	Mode             string `json:"mode"`
	Total            int    `json:"total"`
	Placements       []struct {
		MachineID string  `json:"machineId"`
		Replicas  int     `json:"replicas"`
		Node      *string `json:"node"`
	} `json:"placements"`
	Replicas []struct {
		MachineID string  `json:"machineId"`
		Ordinal   int     `json:"ordinal"`
		Status    string  `json:"status"`
		Error     *string `json:"error"`
	} `json:"replicas"`
	Machines []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"machines"`
	BlockedReason    *string `json:"blockedReason"`
	RedeployRequired bool    `json:"redeployRequired"`
}

func (s replicaState) machineName(id string) string {
	for _, m := range s.Machines {
		if m.ID == id {
			return m.Name
		}
	}
	return id
}

// machineID accepts a machine's name or the start of its id.
func (s replicaState) machineID(ref string) (string, error) {
	var hit string
	for _, m := range s.Machines {
		if strings.EqualFold(m.Name, ref) || m.ID == ref {
			return m.ID, nil
		}
		if strings.HasPrefix(m.ID, ref) {
			if hit != "" {
				return "", fmt.Errorf("%q matches more than one machine", ref)
			}
			hit = m.ID
		}
	}
	if hit == "" {
		return "", fmt.Errorf("no machine %q in this organization", ref)
	}
	return hit, nil
}

func (s replicaState) print() {
	fmt.Fprintf(stdout, "%d %s · strategy %s · traffic %s\n", s.Total, plural(s.Total, "copy", "copies"), s.Strategy, s.Mode)
	for _, p := range s.Placements {
		tag := ""
		if p.MachineID == s.PrimaryMachineID {
			tag = " (primary)"
		}
		fmt.Fprintf(stdout, "  %-24s %d%s\n", s.machineName(p.MachineID), p.Replicas, tag)
		for _, r := range s.Replicas {
			if r.MachineID != p.MachineID {
				continue
			}
			line := fmt.Sprintf("    #%d %s", r.Ordinal, r.Status)
			if r.Error != nil && *r.Error != "" {
				line += ": " + *r.Error
			}
			fmt.Fprintln(stdout, line)
		}
	}
	if s.BlockedReason != nil && s.Total <= 1 {
		fmt.Fprintln(stdout, *s.BlockedReason)
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// replicasCmd shows or sets how many copies run on each machine and how they are balanced.
func replicasCmd(args []string) error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	base := "/projects/" + projectID + "/replicas"
	var cur replicaState
	if err := client.Get(base, &cur); err != nil {
		return err
	}
	action := "show"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		action = args[0]
		args = args[1:]
	}
	switch action {
	case "show", "ls", "list":
		cur.print()
		return nil
	case "set", "scale":
		counts := map[string]int{}
		for _, p := range cur.Placements {
			counts[p.MachineID] = p.Replicas
		}
		for _, a := range args {
			if strings.HasPrefix(a, "--") {
				break
			}
			ref, n, ok := strings.Cut(a, "=")
			if !ok {
				return fmt.Errorf("expected <machine>=<count>, got %q", a)
			}
			count, err := strconv.Atoi(n)
			if err != nil || count < 0 {
				return fmt.Errorf("%q: the count is a whole number", a)
			}
			id, err := cur.machineID(ref)
			if err != nil {
				return err
			}
			counts[id] = count
		}
		strategy, mode := cur.Strategy, cur.Mode
		if v := flagValue(args, "--strategy"); v != "" {
			strategy = v
		}
		if v := flagValue(args, "--mode"); v != "" {
			mode = v
		}
		placements := []map[string]any{}
		for id, n := range counts {
			placements = append(placements, map[string]any{"machineId": id, "replicas": n})
		}
		var resp replicaState
		if err := client.Put(base, map[string]any{"placements": placements, "strategy": strategy, "mode": mode}, &resp); err != nil {
			return roleHint(err)
		}
		resp.print()
		if resp.RedeployRequired {
			fmt.Fprintln(stdout, "The traffic mode changed how hostnames resolve: run `ownship deploy` to apply it.")
		}
		return nil
	default:
		return fmt.Errorf("unknown replicas action %q (show | set <machine>=<n>... [--strategy round_robin|least_conn|ip_hash] [--mode spread|local_first|cloudflare_lb])", action)
	}
}
