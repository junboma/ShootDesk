package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
)

// A media read describes its business record, never a caller-selected table or
// query. Existing handlers still own business access and live NAS permissions.
type mediaRead struct {
	kind, id string
}

func mediaReadPurpose(r *http.Request, route string) (mediaRead, bool) {
	if route == "/api/gallery" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		return mediaRead{kind: "gallery", id: r.URL.Query().Get("media")}, true
	}
	if r.Method != http.MethodGet {
		return mediaRead{}, false
	}
	if route == "/api/gallery-albums" {
		return mediaRead{kind: "albums"}, true
	}
	parts := strings.Split(strings.TrimPrefix(route, "/api/"), "/")
	if len(parts) == 3 && (parts[0] == "booking-images" || parts[0] == "customer-images") || len(parts) == 2 && parts[0] == "package-images" {
		return mediaRead{kind: parts[0], id: parts[1]}, true
	}
	return mediaRead{}, false
}

// Keep identity, settings and the requested relationships in one database
// snapshot. No grant, ACL, session or media authorization is cached here.
func (store *Store) mediaSnapshot(purpose mediaRead) (State, error) {
	st := emptyState()
	tx, err := store.db.Begin()
	if err != nil {
		return st, err
	}
	defer tx.Rollback()
	var raw string
	if err = tx.QueryRow("SELECT revision,settings FROM studio_meta WHERE id=1").Scan(&st.Revision, &raw); err != nil {
		return st, err
	}
	if err = json.Unmarshal([]byte(raw), &st.Settings); err != nil {
		return st, err
	}
	if err = readCollections(tx, &st, []string{"members"}); err != nil {
		return st, err
	}
	switch purpose.kind {
	case "gallery":
		if purpose.id != "" {
			if err = readMediaRecord(tx, &st.Media, "SELECT payload FROM media WHERE id=?", purpose.id); err == nil && len(st.Media) != 0 {
				if booking := s(st.Media[0], "bookingId"); booking != "" {
					err = readMediaRecord(tx, &st.Bookings, "SELECT payload FROM bookings WHERE id=?", booking)
				}
			}
		}
	case "albums":
		// Automatic folders must exclude all registered/curated media paths.
		err = readCollections(tx, &st, []string{"media"})
	case "booking-images":
		err = readMediaRecord(tx, &st.Bookings, "SELECT payload FROM bookings WHERE id=?", purpose.id)
	case "customer-images":
		if err = readMediaRecord(tx, &st.Customers, "SELECT payload FROM customers WHERE id=?", purpose.id); err == nil && len(st.Customers) != 0 {
			// Only photographer/customer relationships affect customerAccess.
			// Project those two fields; preparation/pricing/history are unrelated.
			err = readMediaRecord(tx, &st.Bookings, "SELECT DISTINCT json_object('photographerId',photographer_id,'customerId',customer_id) FROM bookings WHERE customer_id=?", purpose.id)
		}
	case "package-images":
		err = readMediaRecord(tx, &st.Packages, "SELECT payload FROM packages WHERE id=?", purpose.id)
	default:
		panic("invalid media read purpose")
	}
	return st, err
}

// Queries are fixed by mediaSnapshot above. Missing records remain empty so the
// existing HTTP handler retains its own 404/authorization response semantics.
func readMediaRecord(tx *sql.Tx, into *[]M, query string, id string) error {
	rows, err := tx.Query(query, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		var record M
		if err = rows.Scan(&raw); err != nil {
			return err
		}
		if err = json.Unmarshal([]byte(raw), &record); err != nil {
			return err
		}
		*into = append(*into, record)
	}
	return rows.Err()
}
