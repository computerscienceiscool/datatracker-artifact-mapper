package planner

import "errors"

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
