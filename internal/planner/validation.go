package planner

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// IsCanonicalSourceName shares the exact identity constraints used by target maps.
func IsCanonicalSourceName(name string) bool { return canonicalSourceName(name) }

// DecodeStrictJSON rejects duplicate keys, unknown fields, and trailing values.
func DecodeStrictJSON(raw []byte, destination any) error { return strictTargetJSON(raw, destination) }

// NormalizeMappedTarget validates explicit identifiers without contacting them.
// A valid local map is not evidence of target existence or user authorization.
func NormalizeMappedTarget(target MappedTarget) (MappedTarget, error) {
	origin, err := baseURL(target.BaseURL)
	if target.BaseURL == "" || err != nil || target.Group == "" || len(target.Group) > 100 ||
		!meetingPattern.MatchString(target.Group) || len(target.Meeting) > 100 ||
		!meetingPattern.MatchString(target.Meeting) || len(target.Session) > 20 || !sessionPattern.MatchString(target.Session) {
		return target, errors.New("target map has an invalid origin, group, meeting, or session")
	}
	target.BaseURL = origin
	return target, nil
}

// NormalizeLoopbackOrigin requires an explicit local origin; unlike the
// presentation default, it never silently selects a server or resolves DNS.
func NormalizeLoopbackOrigin(value string) (string, error) {
	if value == "" || strings.ContainsAny(value, "?#") {
		return "", errors.New("explicit loopback editor origin without query or fragment is required")
	}
	origin, err := baseURL(value)
	if err != nil {
		return "", errors.New("editor URL must be an explicit loopback HTTP(S) origin without credentials or a path")
	}
	u, err := url.Parse(origin)
	if err != nil {
		return "", err
	}
	if strings.HasSuffix(u.Host, ":") {
		return "", errors.New("editor origin has an empty port")
	}
	host := strings.ToLower(u.Hostname())
	if port := u.Port(); port != "" {
		n, _ := strconv.Atoi(port)
		u.Host = net.JoinHostPort(host, strconv.Itoa(n))
	} else if strings.Contains(host, ":") {
		u.Host = "[" + host + "]"
	} else {
		u.Host = host
	}
	return u.String(), nil
}
