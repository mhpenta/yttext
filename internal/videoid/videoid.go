// Package videoid validates the bare IDs accepted by the client and CLI.
package videoid

import "regexp"

var pattern = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

func Valid(id string) bool {
	return pattern.MatchString(id)
}
