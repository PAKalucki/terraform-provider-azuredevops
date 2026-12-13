package validate

import (
	"fmt"
	"strings"
)

// BranchName accepts short branch names and fully qualified branch refs.
func BranchName(v interface{}, key string) ([]string, []error) {
	name := v.(string)
	short := strings.TrimPrefix(name, "refs/heads/")
	if short == "" || (strings.HasPrefix(name, "refs/") && short == name) ||
		strings.ContainsAny(short, " ~^:?*[\\\t\n\r") || strings.Contains(short, "..") ||
		strings.Contains(short, "@{") || strings.HasSuffix(short, ".") {
		return nil, []error{fmt.Errorf("%s must be a branch name or refs/heads/<branch>", key)}
	}
	for _, part := range strings.Split(short, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return nil, []error{fmt.Errorf("invalid branch name in %s", key)}
		}
	}
	return nil, nil
}
