package validation

import (
	"fmt"
	"net/url"
	"strings"
)

func Required(v, name string) error {
	if strings.TrimSpace(v) == "" {
		return fmt.Errorf("%s is required", name)
	}
	return nil
}
func Target(v string) error {
	u, e := url.Parse(v)
	if e != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("invalid delivery target")
	}
	return nil
}
