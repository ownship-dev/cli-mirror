// Package jsonview renders JSON responses generically, for the CLI and the TUI.
package jsonview

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode"
)

// Doc is a JSON object that keeps its keys in the server's order, so a generic view reads
// like the response.
type Doc struct {
	Keys []string
	Vals map[string]any
}

func (d *Doc) Get(k string) any {
	if d == nil {
		return nil
	}
	return d.Vals[k]
}

// Str is the field as display text ("" when missing).
func (d *Doc) Str(k string) string {
	v := d.Get(k)
	if v == nil {
		return ""
	}
	return Cell(v)
}

func Decode(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing data after JSON")
	}
	return v, nil
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			d := &Doc{Vals: map[string]any{}}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				k, _ := kt.(string)
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				if _, seen := d.Vals[k]; !seen {
					d.Keys = append(d.Keys, k)
				}
				d.Vals[k] = v
			}
			_, err := dec.Token()
			return d, err
		case '[':
			var list []any
			for dec.More() {
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, v)
			}
			_, err := dec.Token()
			if list == nil {
				list = []any{}
			}
			return list, err
		}
	}
	return tok, nil
}

// cell words a scalar for a table or a pair.
func Cell(v any) string {
	switch t := v.(type) {
	case nil:
		return "—"
	case bool:
		if t {
			return "yes"
		}
		return "no"
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return strconv.FormatInt(i, 10)
		}
		if f, err := t.Float64(); err == nil {
			return strconv.FormatFloat(f, 'f', -1, 64)
		}
		return t.String()
	case string:
		if t == "" {
			return "—"
		}
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, x := range t {
			if _, ok := x.(*Doc); ok {
				return fmt.Sprintf("%d items", len(t))
			}
			parts = append(parts, Cell(x))
		}
		return strings.Join(parts, ", ")
	case *Doc:
		return "…"
	}
	return fmt.Sprint(v)
}

// Image and banner fields carry URLs or data, never useful in a terminal.
var hiddenKeys = map[string]bool{"image": true, "banner": true, "logo": true, "icon": true}

func isScalar(v any) bool {
	switch t := v.(type) {
	case *Doc:
		return false
	case []any:
		for _, x := range t {
			if _, ok := x.(*Doc); ok {
				return false
			}
		}
	}
	return true
}

// Render lays out scalars as aligned pairs, then each nested object and list as its own section.
func Render(v any, title string) string {
	var b strings.Builder
	render(&b, v, title)
	return b.String()
}

func render(b *strings.Builder, v any, title string) {
	switch t := v.(type) {
	case *Doc:
		width := 0
		for _, k := range t.Keys {
			if isScalar(t.Vals[k]) && !hiddenKeys[k] {
				width = max(width, len(k))
			}
		}
		if title != "" {
			b.WriteString("\n" + strings.ToUpper(title) + "\n")
		}
		for _, k := range t.Keys {
			if isScalar(t.Vals[k]) && !hiddenKeys[k] {
				fmt.Fprintf(b, "  %-*s  %s\n", width, k, strings.ReplaceAll(Clean(Cell(t.Vals[k])), "\n", " "))
			}
		}
		for _, k := range t.Keys {
			if !isScalar(t.Vals[k]) {
				render(b, t.Vals[k], joinTitle(title, k))
			}
		}
	case []any:
		if title != "" {
			b.WriteString("\n" + strings.ToUpper(title) + "\n")
		}
		if len(t) == 0 {
			b.WriteString("  (none)\n")
			return
		}
		b.WriteString(Table(t, nil))
	default:
		b.WriteString(Clean(Cell(v)) + "\n")
	}
}

func joinTitle(parent, k string) string {
	if parent == "" {
		return k
	}
	return parent + " › " + k
}

// Columns is the first object's scalar fields, at most eight, for a list with no chosen columns.
func Columns(list []any) []string {
	var cols []string
	if len(list) == 0 {
		return nil
	}
	if first, ok := list[0].(*Doc); ok {
		for _, k := range first.Keys {
			if isScalar(first.Vals[k]) && !hiddenKeys[k] && len(cols) < 8 {
				cols = append(cols, k)
			}
		}
	}
	return cols
}

// Rows reads cols out of each object as display cells.
func Rows(list []any, cols []string) [][]string {
	rows := make([][]string, 0, len(list))
	for _, x := range list {
		d, _ := x.(*Doc)
		row := make([]string, len(cols))
		for i, c := range cols {
			row[i] = Cell(d.Get(c))
		}
		rows = append(rows, row)
	}
	return rows
}

// Table renders a list of objects; cols picks and orders the columns (nil: Columns).
func Table(list []any, cols []string) string {
	if cols == nil {
		cols = Columns(list)
	}
	if cols == nil {
		parts := make([]string, 0, len(list))
		for _, x := range list {
			parts = append(parts, Cell(x))
		}
		return "  " + Clean(strings.Join(parts, ", ")) + "\n"
	}
	header := make([]string, len(cols))
	for i, c := range cols {
		header[i] = strings.ToUpper(c)
	}
	var b strings.Builder
	w := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, strings.Join(header, "\t"))
	for _, r := range Rows(list, cols) {
		for i := range r {
			r[i] = strings.NewReplacer("\t", " ", "\n", " ").Replace(Clean(r[i]))
		}
		fmt.Fprintln(w, strings.Join(r, "\t"))
	}
	_ = w.Flush()
	return b.String()
}

// Clean drops control characters (ESC included) so text written by other orgs can't drive
// the terminal.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, s)
}
