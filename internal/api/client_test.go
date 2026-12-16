package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStreamReadsNumericFramesAndArchivedBatches(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "data: {\"seq\":1,\"stream\":2,\"text\":\"live\",\"ts\":1}\n\n")
		fmt.Fprint(w, "data: [{\"seq\":2,\"stream\":5,\"text\":\"a\",\"ts\":1},{\"seq\":3,\"stream\":1,\"text\":\"b\",\"ts\":1}]\n\n")
	}))
	defer srv.Close()
	var got []string
	c := New(srv.URL, "t")
	if err := c.Stream("/x", func(s int, text string) { got = append(got, fmt.Sprintf("%d:%s", s, text)) }); err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "2:live,5:a,1:b" {
		t.Fatalf("got %v", got)
	}
}
