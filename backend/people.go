package main

import (
	"strings"
	"unicode"
)

var workRoleOrder = []string{"photographer", "makeup", "assistant"}

// Access privileges remain in role. Work identities only describe which tasks
// a person can undertake, never grant administrator/coordinator privileges.
func memberWorkRoles(m M) []string {
	roles := []string{}
	if s(m, "mergedInto") != "" {
		return roles
	}
	if raw, ok := m["workRoles"]; ok {
		for _, role := range workRoleOrder {
			if contains(raw, role) {
				roles = append(roles, role)
			}
		}
	} else {
		for _, role := range workRoleOrder {
			if s(m, "role") == role {
				roles = append(roles, role)
			}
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
	if u.WorkRoles != nil {
		for _, r := range u.WorkRoles {
			if r == role {
				return true
			}
		}
		return false
	}
	return u.Role == role
}
func canOperateBookings(u User) bool { return manages(u) || userWorks(u, "photographer") }
func memberFinancial(m M) bool {
	return s(m, "role") == "admin" || s(m, "role") == "coordinator" || memberWorks(m, "photographer")
}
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

func validateMemberWorkChange(st State, id string, after M) {
	for _, b := range st.Bookings {
		if s(b, "photographerId") == id && !memberWorks(after, "photographer") {
			fail(409, "此人员有关联摄影预约，请保留摄影师身份")
		}
		if s(b, "makeupArtistId") == id && !memberWorks(after, "makeup") {
			fail(409, "此人员有关联化妆任务，请保留化妆师身份")
		}
		if contains(b["assistantIds"], id) && !memberWorks(after, "assistant") {
			fail(409, "此人员有关联助理任务，请保留助理身份")
		}
	}
	if !memberFinancial(after) {
		for _, row := range st.DailyIncome {
			if s(row, "ownerId") == id {
				fail(409, "此成员有打野收入，请保留经营权限或摄影师身份；离职可停用")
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
