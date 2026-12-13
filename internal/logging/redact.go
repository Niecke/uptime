package logging

import "net/url"

const redacted = "***"

// RedactURL returns raw reduced to what is safe to log: scheme and host.
// Userinfo, path, query and fragment may carry secrets (a Slack webhook URL is
// itself the credential) and are never returned.
func RedactURL(raw string) string {
	if raw == "" {
		return ""
	}

	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return redacted
	}

	safe := u.Scheme + "://" + u.Host
	if u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		safe += "/" + redacted
	}
	return safe
}
