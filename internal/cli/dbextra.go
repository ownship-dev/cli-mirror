package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/ownship/cli/internal/api"
)

const databasesExtraUsage = `                   | recreate <id> [--size GB] | engine <id> docker|podman|podman_rootless|default
                   | network <id> --net-mode dhcp|static [--net-ip … --net-cidr … --net-gateway …]
                   | query <id> "SQL" | - [--db NAME] [--read-only] [--json]   (redis: commands, mongo: shell)
                   | tables <id> [--db NAME]                   schema browser (SQL engines)`

// databaseCreateFlags adds the create fields beyond name/type/size/network.
func databaseCreateFlags(args []string, body map[string]any) error {
	for flag, field := range map[string]string{"--memory": "memoryMb", "--vcpu": "vcpu"} {
		if err := intFlag(args, flag, field, body); err != nil {
			return err
		}
	}
	_, memoryGiven := body["memoryMb"]
	if err := runtimeFlags(args, body, !memoryGiven); err != nil {
		return err
	}
	for flag, field := range map[string]string{"--version": "version", "--node": "node"} {
		if v := flagValue(args, flag); v != "" {
			body[field] = v
		}
	}
	if v := flagValue(args, "--engine"); v != "" {
		e, err := engineValue(v)
		if err != nil {
			return err
		}
		body["containerEngine"] = e
	}
	return nil
}

// databasesExtra handles the actions added after the first cut; ok is false otherwise.
func databasesExtra(client *api.Client, action string, args []string) (bool, error) {
	switch action {
	case "recreate", "engine", "network", "query", "tables":
	default:
		return false, nil
	}
	ids := positional(withoutBools(args, "--read-only", "--json", "--yes"))
	if len(ids) == 0 {
		return true, fmt.Errorf("usage: ownship databases %s <id> …", action)
	}
	id := ids[0]
	base := "/databases/" + id
	switch action {
	case "recreate":
		body := map[string]any{}
		if err := intFlag(args, "--size", "sizeGb", body); err != nil {
			return true, err
		}
		if !confirm("Re-provision this database with an empty volume? Use it only when the container was deleted outside Ownship.", hasFlag(args, "--yes")) {
			return true, fmt.Errorf("aborted")
		}
		if err := client.Post(base+"/recreate", body, nil); err != nil {
			return true, roleHint(err)
		}
		fmt.Fprintln(stdout, "Re-provisioning; restore a backup once it is live (`ownship backups --db "+id+"`).")
		return true, nil
	case "engine":
		if len(ids) < 2 {
			return true, fmt.Errorf("usage: ownship databases engine <id> docker|podman|podman_rootless|default")
		}
		e, err := engineValue(ids[1])
		if err != nil {
			return true, err
		}
		if !confirm("Switching engines re-provisions the database and copies its volume. Continue?", hasFlag(args, "--yes")) {
			return true, fmt.Errorf("aborted")
		}
		if err := client.Patch(base+"/container-engine", map[string]any{"containerEngine": e}); err != nil {
			return true, roleHint(err)
		}
		fmt.Fprintln(stdout, "Engine switch started.")
		return true, nil
	case "network":
		body := map[string]any{}
		parseNetworkFlags(args, body)
		nc, ok := body["network"]
		if !ok {
			return true, fmt.Errorf("pass at least --net-mode dhcp|static")
		}
		if err := client.Patch(base+"/network", nc); err != nil {
			return true, roleHint(err)
		}
		fmt.Fprintln(stdout, "Network updated.")
		return true, nil
	case "tables":
		return true, databaseTables(client, id, flagValue(args, "--db"))
	default:
		src := ""
		if len(ids) > 1 {
			src = ids[1]
		}
		if (src == "" || src == "-") && capturing {
			return true, errNoPrompt
		}
		if src == "" || src == "-" {
			b, err := io.ReadAll(os.Stdin)
			if err != nil {
				return true, err
			}
			src = string(b)
		}
		if strings.TrimSpace(src) == "" {
			return true, fmt.Errorf(`usage: ownship databases query <id> "SQL" (or pipe it on stdin)`)
		}
		return true, databaseQuery(client, id, src, flagValue(args, "--db"), hasFlag(args, "--read-only"), hasFlag(args, "--json"))
	}
}

// withoutBools drops valueless flags so positional() doesn't swallow the next argument.
func withoutBools(args []string, flags ...string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		drop := false
		for _, f := range flags {
			drop = drop || a == f
		}
		if !drop {
			out = append(out, a)
		}
	}
	return out
}

// resolveService accepts a name or an id and returns the id the routes need.
func resolveService(client *api.Client, needle string) (*api.ManagedService, error) {
	var services []api.ManagedService
	if err := client.Get("/databases", &services); err != nil {
		return nil, err
	}
	for i, s := range services {
		if s.ID == needle || s.Name == needle {
			return &services[i], nil
		}
	}
	return nil, fmt.Errorf("no database %q (see `ownship databases`)", needle)
}

type studioResult struct {
	Columns []struct {
		Name string `json:"name"`
	} `json:"columns"`
	Rows         [][]*string `json:"rows"`
	RowsAffected int         `json:"rowsAffected"`
	Truncated    bool        `json:"truncated"`
	Command      string      `json:"command"`
	DurationMs   float64     `json:"durationMs"`
}

type studioError struct {
	Message   string `json:"message"`
	Detail    string `json:"detail"`
	Statement int    `json:"statement"`
}

// databaseQuery runs SQL, redis-cli lines or a mongosh script through the studio, never the
// durable queue, so a write can't replay.
func databaseQuery(client *api.Client, id, src, database string, readOnly, asJSON bool) error {
	svc, err := resolveService(client, id)
	if err != nil {
		return err
	}
	id, engine := svc.ID, svc.Type
	var raw json.RawMessage
	switch engine {
	case "redis":
		db := database
		if db == "" {
			db = "0"
		}
		err = client.Post("/databases/"+id+"/studio/redis/exec", map[string]any{"db": db, "script": src, "readOnly": readOnly}, &raw)
	case "mongo":
		if database == "" {
			database = "admin"
		}
		err = client.Post("/databases/"+id+"/studio/mongo/shell", map[string]any{"database": database, "script": src, "readOnly": readOnly}, &raw)
	default:
		body := map[string]any{"sql": src, "readOnly": readOnly}
		if database != "" {
			body["database"] = database
		}
		err = client.Post("/databases/"+id+"/studio/query", body, &raw)
	}
	if err != nil {
		return roleHint(err)
	}
	if asJSON || engine == "redis" || engine == "mongo" {
		return printNoSQL(raw, asJSON)
	}
	var run struct {
		Results []studioResult `json:"results"`
		Error   *studioError   `json:"error"`
	}
	if err := json.Unmarshal(raw, &run); err != nil {
		return err
	}
	for i, r := range run.Results {
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		if len(r.Columns) == 0 {
			fmt.Fprintf(stdout, "%s: %d row(s) affected (%.0f ms)\n", orDash(safeText(r.Command)), r.RowsAffected, r.DurationMs)
			continue
		}
		header := make([]string, len(r.Columns))
		for j, c := range r.Columns {
			header[j] = strings.ToUpper(c.Name)
		}
		rows := make([][]string, len(r.Rows))
		for j, row := range r.Rows {
			rows[j] = make([]string, len(row))
			for k, cell := range row {
				if cell == nil {
					rows[j][k] = "NULL"
				} else {
					rows[j][k] = strings.ReplaceAll(*cell, "\n", "⏎")
				}
			}
		}
		table(header, rows)
		note := ""
		if r.Truncated {
			note = ", truncated"
		}
		fmt.Fprintf(stdout, "(%d row(s), %.0f ms%s)\n", len(r.Rows), r.DurationMs, note)
	}
	if run.Error != nil {
		return fmt.Errorf("statement %d: %s", run.Error.Statement+1, strings.TrimSpace(run.Error.Message+"\n"+run.Error.Detail))
	}
	return nil
}

// printNoSQL prints redis/mongo replies as indented JSON, the shape both studios return.
func printNoSQL(raw json.RawMessage, asJSON bool) error {
	var out struct {
		Results []json.RawMessage `json:"results"`
		Error   *studioError      `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || asJSON {
		fmt.Fprintln(stdout, string(raw))
		return err
	}
	for _, r := range out.Results {
		var v map[string]any
		_ = json.Unmarshal(r, &v)
		label := ""
		if argv, ok := v["argv"].([]any); ok {
			parts := make([]string, len(argv))
			for i, a := range argv {
				parts[i] = fmt.Sprint(a)
			}
			label = strings.Join(parts, " ")
		} else if s, ok := v["source"].(string); ok {
			label = s
		}
		var body any = v["reply"]
		if docs, ok := v["documents"]; ok {
			body = docs
		}
		if body == nil {
			body = v["label"]
		}
		pretty, _ := json.MarshalIndent(body, "", "  ")
		fmt.Fprintf(stdout, "> %s\n%s\n", label, pretty)
	}
	if out.Error != nil {
		return fmt.Errorf("statement %d: %s", out.Error.Statement+1, out.Error.Message)
	}
	return nil
}

func databaseTables(client *api.Client, needle, database string) error {
	svc, err := resolveService(client, needle)
	if err != nil {
		return err
	}
	id := svc.ID
	if database == "" {
		var dbs struct {
			Databases []string `json:"databases"`
			Current   string   `json:"current"`
		}
		if err := client.Get("/databases/"+id+"/studio/databases", &dbs); err != nil {
			return roleHint(err)
		}
		database = dbs.Current
		if database == "" && len(dbs.Databases) > 0 {
			database = dbs.Databases[0]
		}
		fmt.Fprintf(stdout, "Databases: %s (showing %s; pick one with --db)\n\n", strings.Join(dbs.Databases, ", "), database)
	}
	var objs struct {
		Objects []struct {
			Schema       string `json:"schema"`
			Name         string `json:"name"`
			Kind         string `json:"kind"`
			RowsEstimate *int64 `json:"rowsEstimate"`
			SizeBytes    *int64 `json:"sizeBytes"`
		} `json:"objects"`
	}
	if err := client.Get("/databases/"+id+"/studio/objects?database="+url.QueryEscape(database), &objs); err != nil {
		return roleHint(err)
	}
	rows := make([][]string, 0, len(objs.Objects))
	for _, o := range objs.Objects {
		est, size := "—", "—"
		if o.RowsEstimate != nil {
			est = "~" + strconv.FormatInt(*o.RowsEstimate, 10)
		}
		if o.SizeBytes != nil {
			size = fmtBytes(*o.SizeBytes)
		}
		rows = append(rows, []string{o.Schema, o.Name, o.Kind, est, size})
	}
	table([]string{"SCHEMA", "NAME", "KIND", "ROWS", "SIZE"}, rows)
	return nil
}
