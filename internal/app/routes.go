package app

import "strings"

const (
	routeWritePrefix      = "/write/"
	routeReadPrefix       = "/read/"
	routeWorldPrefix      = "/world/"
	routeRoleplayPrefix   = "/roleplay/"
	routePromptsPrefix    = "/prompts/"
	routeTranslatePrefix  = "/translate/"
	routeManuscriptPrefix = "/manuscript/"
	routeBranchesPrefix   = "/branches/"

	routeWritePattern      = "/write/{id}"
	routeReadPattern       = "/read/{id}"
	routeWorldPattern      = "/world/{id}"
	routeRoleplayPattern   = "/roleplay/{id}"
	routePromptsPattern    = "/prompts/{id}"
	routeTranslatePattern  = "/translate/{id}"
	routeManuscriptPattern = "/manuscript/{id}"
	routeBranchesPattern   = "/branches/{id}"
)

var projectRoutePrefixes = [...]string{
	routeWritePrefix,
	routeReadPrefix,
	routeWorldPrefix,
	routeRoleplayPrefix,
	routePromptsPrefix,
	routeTranslatePrefix,
	routeManuscriptPrefix,
}

func routeWrite(id string) string      { return routeWritePrefix + id }
func routeRead(id string) string       { return routeReadPrefix + id }
func routeWorld(id string) string      { return routeWorldPrefix + id }
func routeRoleplay(id string) string   { return routeRoleplayPrefix + id }
func routePrompts(id string) string    { return routePromptsPrefix + id }
func routeTranslate(id string) string  { return routeTranslatePrefix + id }
func routeManuscript(id string) string { return routeManuscriptPrefix + id }
func routeBranches(id string) string   { return routeBranchesPrefix + id }

func projectIDFromPath(path string) string {
	for _, prefix := range projectRoutePrefixes {
		if id, ok := strings.CutPrefix(path, prefix); ok {
			return id
		}
	}
	return ""
}

func isWriteRoute(path string) bool      { return strings.HasPrefix(path, routeWritePrefix) }
func isReadRoute(path string) bool       { return strings.HasPrefix(path, routeReadPrefix) }
func isWorldRoute(path string) bool      { return strings.HasPrefix(path, routeWorldPrefix) }
func isRoleplayRoute(path string) bool   { return strings.HasPrefix(path, routeRoleplayPrefix) }
func isPromptsRoute(path string) bool    { return strings.HasPrefix(path, routePromptsPrefix) }
func isTranslateRoute(path string) bool  { return strings.HasPrefix(path, routeTranslatePrefix) }
func isManuscriptRoute(path string) bool { return strings.HasPrefix(path, routeManuscriptPrefix) }
func isBranchesRoute(path string) bool   { return strings.HasPrefix(path, routeBranchesPrefix) }
