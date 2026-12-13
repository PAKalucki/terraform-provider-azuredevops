package validate

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func Url(i interface{}, key string) (_ []string, errors []error) {
	url, ok := i.(string)
	if !ok {
		errors = append(errors, fmt.Errorf("expected type of %q to be string", key))
		return
	}
	if strings.HasSuffix(url, "/") {
		errors = append(errors, fmt.Errorf("%q should not end with slash, got %q.", key, url))
		return
	}
	return validation.IsURLWithHTTPorHTTPS(url, key)
}

// PublicHTTPSURL checks URL fields persisted in Terraform state. Credentials
// belong in separate secret inputs. Never quote a rejected URL in an error.
func PublicHTTPSURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

func PublicHTTPS(v interface{}, key string) ([]string, []error) {
	if !PublicHTTPSURL(v.(string)) {
		return nil, []error{fmt.Errorf("%s must be an HTTPS URL without user info, query or fragment", key)}
	}
	return nil, nil
}
