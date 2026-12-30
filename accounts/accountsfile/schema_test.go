package accountsfile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/accounts/provider"
)

func TestThePublishedSchemaIsCurrent(t *testing.T) {
	const published = "schema/" + SchemaName
	want, err := Schema()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile("../" + published); err != nil || string(got) != string(want) {
		t.Errorf("%s is stale (%v): run `just accounts::schema`", published, err)
	}
}

func TestTheSchemaSaysWhatParseTakes(t *testing.T) {
	data, err := Schema()
	if err != nil {
		t.Fatal(err)
	}
	type node struct {
		Enum       []string        `json:"enum"`
		Default    any             `json:"default"`
		Required   []string        `json:"required"`
		Properties map[string]node `json:"properties"`
		Items      *node           `json:"items"`
	}
	var schema node
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	account := schema.Properties["accounts"].Items
	if got := strings.Join(account.Required, " "); got != "id identity" {
		t.Errorf("an account needs %q", got)
	}
	if got := strings.Join(account.Properties["provider"].Enum, ", "); got != provider.Known.NameList() {
		t.Errorf("the providers are %q", got)
	}
	if poll := account.Properties["poll-minutes"]; poll.Default != 15.0 {
		t.Errorf("poll-minutes is %v by itself", poll.Default)
	}
	for former := range formerKeys {
		if _, there := account.Properties[former]; there {
			t.Errorf("the schema has the former key %s", former)
		}
	}
}

func TestTheSchemaIsBesideAFileThatNamesIt(t *testing.T) {
	s := storeIn(t, t.TempDir())
	if err := s.KeepSchema(); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(Config{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(s.File)
	if err != nil {
		t.Fatal(err)
	}
	line, _, _ := strings.Cut(string(data), "\n")
	_, named, ok := strings.Cut(line, "$schema=")
	if !ok {
		t.Fatalf("the file begins with %q", line)
	}
	want, err := Schema()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(filepath.Dir(s.File), named)); err != nil || string(got) != string(want) {
		t.Errorf("%s holds %d bytes, %v", named, len(got), err)
	}

	blocked := storeIn(t, t.TempDir())
	write(t, filepath.Dir(blocked.File), "not a directory")
	if err := blocked.KeepSchema(); err == nil {
		t.Error("a schema that cannot be written gave no error")
	}
}
