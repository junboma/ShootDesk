package main

// A businessAccess is local to one immutable request/transaction snapshot.
// It owns both direct checks and batch relationship indexes. It never replaces
// session revalidation, application directory grants or current NAS user ACLs.
type businessAccess struct {
	state                 State
	member                string
	manager, photographer bool
	single                bool
	customers, bookings   map[string]bool
}

func newBusinessAccess(st State, u User) *businessAccess {
	return &businessAccess{state: st, member: memberID(u), manager: manages(u), photographer: userWorks(u, "photographer")}
}

// Index only the relation a batch actually needs. Single-record callers keep
// short-circuit scans, so one image check never allocates a full batch index.
func (a *businessAccess) related(field, target string) bool {
	index := a.customers
	if field == "id" {
		index = a.bookings
	}
	if index != nil {
		return index[target]
	}
	if !a.single {
		index = map[string]bool{}
	}
	for _, b := range a.state.Bookings {
		if s(b, "photographerId") != a.member {
			continue
		}
		key := s(b, field)
		if a.single {
			if key == target {
				return true
			}
		} else {
			index[key] = true
		}
	}
	if a.single {
		return false
	}
	if field == "id" {
		a.bookings = index
	} else {
		a.customers = index
	}
	return index[target]
}
func (a *businessAccess) customer(c M) bool {
	if a.manager {
		return true
	}
	if !a.photographer {
		return false
	}
	if s(c, "ownerId") == a.member {
		return true
	}
	return a.related("customerId", s(c, "id"))
}
func (a *businessAccess) editMedia(m M) bool {
	if a.manager {
		return true
	}
	if !a.photographer {
		return false
	}
	if s(m, "bookingId") == "" {
		return s(m, "ownerId") == a.member
	}
	return a.related("id", s(m, "bookingId"))
}
func (a *businessAccess) readMedia(m M) bool {
	return s(m, "purpose") == "sample" || a.editMedia(m)
}
func customerAccess(st State, u User, c M) bool {
	access := newBusinessAccess(st, u)
	access.single = true
	return access.customer(c)
}
func mediaAccess(st State, u User, m M) bool {
	access := newBusinessAccess(st, u)
	access.single = true
	return access.editMedia(m)
}
