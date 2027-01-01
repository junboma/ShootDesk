package main

import (
	"strings"
	"unicode"
)

var workRoleOrder = []string{"photographer", "makeup", "assistant", "videographer", "other"}

// Access privileges remain in role. Work identities only describe which tasks
// a person can undertake, never grant administrator/coordinator privileges.
func memberWorkRoles(m M) []string {
	roles := []string{}
	if s(m, "mergedInto") != "" {
		return roles
	}
	for _, role := range workRoleOrder {
		if contains(m["workRoles"], role) {
			roles = append(roles, role)
		}
	}
	return roles
}
func memberWorks(m M, role string) bool {
	for _, r := range memberWorkRoles(m) {
		if r == role {
			return true
		}
	}
	return false
}
func userWorks(u User, role string) bool {
	for _, r := range u.WorkRoles {
		if r == role {
			return true
		}
	}
	return false
}

// Work identity describes a job. Business authority is explicit and scoped by owns().
// Missing flags retain existing photography accounts' effective access.
func canRunBusiness(u User) bool {
	if manages(u) {
		return true
	}
	if u.BusinessAccess != nil {
		return *u.BusinessAccess
	}
	return userWorks(u, "photographer")
}
func memberCanRunBusiness(m M) bool {
	if s(m, "role") == "admin" || s(m, "role") == "coordinator" {
		return true
	}
	if flag, ok := m["businessAccess"].(bool); ok {
		return flag
	}
	return memberWorks(m, "photographer")
}
func memberBusinessPermission(m M) *bool { flag := memberCanRunBusiness(m); return &flag }
func personName(raw any) string {
	name := txt(raw, 40, true)
	for _, r := range name {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			fail(400, "姓名不能包含控制字符或不可见格式字符")
		}
	}
	return name
}
func personNameKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), ""))
}

// Legacy duplicate records are retained without renaming or merging. A write
// may remove a collision but cannot create or enlarge a duplicate-name group.
func validateMemberNames(before, after []M) {
	old := map[string]map[string]bool{}
	for _, m := range before {
		if s(m, "mergedInto") != "" {
			continue
		}
		k := personNameKey(s(m, "name"))
		if old[k] == nil {
			old[k] = map[string]bool{}
		}
		old[k][s(m, "id")] = true
	}
	groups := map[string][]M{}
	for _, m := range after {
		if s(m, "mergedInto") != "" {
			continue
		}
		k := personNameKey(s(m, "name"))
		groups[k] = append(groups[k], m)
	}
	for key, group := range groups {
		if len(group) < 2 {
			continue
		}
		for _, m := range group {
			if !old[key][s(m, "id")] {
				fail(409, "人员姓名已存在，请使用唯一姓名或可区分的昵称；已有同名人员需由管理员核对处理")
			}
		}
	}
}

func bookingParticipants(b M) []string {
	ids := []string{}
	seen := map[string]bool{}
	for _, id := range append(staffIDs(b), s(b, "photographerId")) {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids
}
