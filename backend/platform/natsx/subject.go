package natsx

import "strings"

// nats subject wildcard characters
const wildcardChars = ".*>"

func endsWithWildcard(subject string) bool {
	if len(subject) == 0 {
		return false
	}
	return strings.IndexByte(wildcardChars, subject[len(subject)-1]) != -1
}

func isValidSubject(subject string) bool {

	return subject != "" && !endsWithWildcard(subject)
}

func isValidSubjectSuffix(suffix string) bool {
	return suffix != "" && !strings.ContainsAny(suffix, wildcardChars)
}
