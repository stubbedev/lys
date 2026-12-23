package configfile

import "testing"

func TestTheFilesOfAPersonKeepTheirNames(t *testing.T) {
	if Main != "config.yaml" || Runtime != "runtime.yaml" {
		t.Error("a config that is on disk is not read any more")
	}
}
