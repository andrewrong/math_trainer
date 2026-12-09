package handler

import "strings"

// literacyMarkKinds are the accepted recognition-test marks.
var literacyMarkKinds = map[string]bool{
	"literacy-known":    true,
	"literacy-hesitant": true,
	"literacy-unknown":  true,
}

func isLiteracyKind(kind string) bool {
	return strings.HasPrefix(kind, "literacy-")
}
