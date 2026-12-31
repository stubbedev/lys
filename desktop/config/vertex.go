package config

import (
	"github.com/stubbedev/lys/lib/lazy"
	"github.com/stubbedev/lys/lib/urischeme"
)

// urlName is a name that stands in an address as it is: that of a project, a
// location or a version.
var urlName = lazy.Regexp{Pattern: `^[a-z0-9]([a-z0-9.:-]*[a-z0-9])?$`}

// vertexURL is where the models of Vertex AI are asked in location, one of its
// regions, a part of the world that has several, or `global`.
func vertexURL(location string) string {
	const domain = "googleapis.com"
	switch location {
	case "global":
		return urischeme.HTTPS + "aiplatform." + domain
	case "us", "eu":
		return urischeme.HTTPS + "aiplatform." + location + ".rep." + domain
	}
	return urischeme.HTTPS + location + "-aiplatform." + domain
}
