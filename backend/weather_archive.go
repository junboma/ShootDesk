package main

import (
	"encoding/json"
	"fmt"
	"time"
)

// Archive only an observation actually reported today. Never store a forecast
// as historical fact, and never overwrite a manually recorded summary.
func (store *Store) archiveWeatherObservation(city string, current M) (M, error) {
	store.writes.Lock()
	defer store.writes.Unlock()
	tx, err := store.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var raw string
	if err = tx.QueryRow("SELECT settings FROM studio_meta WHERE id=1").Scan(&raw); err != nil {
		return nil, err
	}
	settings := M{}
	if err = json.Unmarshal([]byte(raw), &settings); err != nil {
		return nil, err
	}
	records := merge(obj(settings["weatherRecords"]), M{})
	day := time.Now().UTC().Add(8 * time.Hour).Format("2006-01-02")
	key := day + "/" + city
	if len(s(current, "reporttime")) >= 10 && s(current, "reporttime")[:10] == day && s(current, "weather") != "" && (records[key] == nil || s(obj(records[key]), "recordedBy") == "weather-auto") && (records[key] != nil || len(records) < 3660) {
		records[key] = M{"date": day, "city": city, "cityName": s(current, "city"), "summary": fmt.Sprintf("实况留存：%s · %s℃（%s）", s(current, "weather"), s(current, "temperature"), s(current, "reporttime")), "recordedAt": time.Now().UTC().Format(time.RFC3339), "recordedBy": "weather-auto", "winddirection": s(current, "winddirection"), "windpower": s(current, "windpower"), "humidity": s(current, "humidity")}
		settings["weatherRecords"] = records
		if _, err = tx.Exec("UPDATE studio_meta SET settings=?,revision=revision+1 WHERE id=1", jsonText(settings)); err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	history := M{}
	for key, value := range records {
		r := obj(value)
		if s(r, "city") == city {
			history[key] = value
		}
	}
	return history, nil
}
