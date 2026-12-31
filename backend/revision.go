package main

import "encoding/json"

// Named read purposes keep identity-only tools independent of unrelated
// business collections without weakening per-request session authorization.
func (store *Store) revisionSnapshot() (State, error)       { return store.toolSnapshot(false) }
func (store *Store) configuredToolSnapshot() (State, error) { return store.toolSnapshot(true) }
func (store *Store) toolSnapshot(settings bool) (State, error) {
	st := emptyState()
	tx, err := store.db.Begin()
	if err != nil {
		return st, err
	}
	defer tx.Rollback()
	if settings {
		var raw string
		err = tx.QueryRow("SELECT revision,settings FROM studio_meta WHERE id=1").Scan(&st.Revision, &raw)
		if err == nil {
			err = json.Unmarshal([]byte(raw), &st.Settings)
		}
	} else {
		err = tx.QueryRow("SELECT revision FROM studio_meta WHERE id=1").Scan(&st.Revision)
	}
	if err != nil {
		return st, err
	}
	err = readCollections(tx, &st, []string{"members"})
	return st, err
}
