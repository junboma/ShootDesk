package main

// Occupancy is indexed once per snapshot and shared across saving, querying
// and replacement. Assignment authority and rotation policy stay with callers.
type personnelSchedule struct {
	members  map[string]M
	occupied map[string][]M
}

func newPersonnelSchedule(st State) *personnelSchedule {
	schedule := &personnelSchedule{members: map[string]M{}, occupied: map[string][]M{}}
	for _, m := range st.Members {
		schedule.members[s(m, "id")] = m
	}
	for _, b := range st.Bookings {
		if s(b, "status") == "cancelled" {
			continue
		}
		for _, id := range bookingParticipants(b) {
			schedule.occupied[id] = append(schedule.occupied[id], b)
		}
	}
	return schedule
}
func scheduleCovers(m M, start, end string) bool {
	for _, raw := range slotsFor(obj(m["availability"]), start[:10]) {
		slot := obj(raw)
		if start[11:] >= s(slot, "start") && end[11:] <= s(slot, "end") {
			return true
		}
	}
	return false
}
func (p *personnelSchedule) conflicts(id string, booking M) bool {
	for _, b := range p.occupied[id] {
		if s(b, "id") != s(booking, "id") && s(booking, "start") < s(b, "end") && s(booking, "end") > s(b, "start") {
			return true
		}
	}
	return false
}
func (p *personnelSchedule) ensure(booking M) {
	if s(booking, "status") == "cancelled" {
		return
	}
	for _, id := range bookingParticipants(booking) {
		if p.conflicts(id, booking) {
			fail(409, "同一人员的摄影、化妆、助理或休息安排存在时间冲突")
		}
	}
}
func (p *personnelSchedule) fits(booking, member M) bool {
	return yes(member, "active") && s(member, "mergedInto") == "" && scheduleCovers(member, s(booking, "start"), s(booking, "end")) && !p.conflicts(s(member, "id"), booking)
}
func (p *personnelSchedule) dailyLoad(id, day, except string) int {
	count := 0
	for _, b := range p.occupied[id] {
		if s(b, "id") != except && s(b, "kind") == "shoot" && s(b, "start") < day+"T24:00" && s(b, "end") > day+"T00:00" {
			count++
		}
	}
	return count
}
func (p *personnelSchedule) freeMinutes(ids []any, day string) []bool {
	free := make([]bool, 1440)
	for i := range free {
		free[i] = true
	}
	for _, raw := range ids {
		id := raw.(string)
		m := p.members[id]
		if m == nil || !yes(m, "active") {
			fail(400, "查询人员无效")
		}
		slots := make([]bool, 1440)
		for _, raw := range slotsFor(obj(m["availability"]), day) {
			slot := obj(raw)
			for i, z := staffMinute(s(slot, "start")), staffMinute(s(slot, "end")); i < z && i < 1440; i++ {
				slots[i] = true
			}
		}
		for _, b := range p.occupied[id] {
			if s(b, "start") >= day+"T24:00" || s(b, "end") <= day+"T00:00" {
				continue
			}
			a, z := 0, 1440
			if s(b, "start")[:10] == day {
				a = staffMinute(s(b, "start")[11:])
			}
			if s(b, "end")[:10] == day {
				z = staffMinute(s(b, "end")[11:])
			}
			for i := a; i < z && i < 1440; i++ {
				slots[i] = false
			}
		}
		for i := range free {
			free[i] = free[i] && slots[i]
		}
	}
	return free
}
