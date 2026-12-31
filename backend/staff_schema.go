package main

import "database/sql"

// Business records participate in normal snapshots/backups. Transport records
// and bindings are private runtime data and are invalidated on restore.
var staffSchema = []string{
	`CREATE TABLE IF NOT EXISTS staffWorkflows(id TEXT PRIMARY KEY,position INTEGER NOT NULL,payload TEXT NOT NULL CHECK(json_valid(payload)),CHECK(id=json_extract(payload,'$.id')))`,
	`CREATE TABLE IF NOT EXISTS app_staff_bindings(member_id TEXT PRIMARY KEY,app_id TEXT NOT NULL,tenant TEXT NOT NULL,open_id TEXT NOT NULL,generation TEXT NOT NULL,UNIQUE(app_id,tenant,open_id))`,
	`CREATE TABLE IF NOT EXISTS app_staff_codes(hash TEXT PRIMARY KEY,member_id TEXT NOT NULL,expires INTEGER NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS app_staff_inbox(id TEXT PRIMARY KEY,app_revision TEXT NOT NULL,tenant TEXT NOT NULL,open_id TEXT NOT NULL,message_id TEXT NOT NULL,kind TEXT NOT NULL,body TEXT NOT NULL,status TEXT NOT NULL DEFAULT 'pending',error TEXT NOT NULL DEFAULT '',created_at INTEGER NOT NULL)`,
	`CREATE INDEX IF NOT EXISTS app_staff_inbox_pending ON app_staff_inbox(status,created_at,id)`,
	`CREATE INDEX IF NOT EXISTS app_staff_inbox_message ON app_staff_inbox(app_revision,message_id,open_id) WHERE kind='message'`,
	`CREATE TABLE IF NOT EXISTS app_staff_invites(id TEXT PRIMARY KEY,code_hash TEXT NOT NULL UNIQUE,member_id TEXT NOT NULL,app_revision TEXT NOT NULL,expires INTEGER NOT NULL,open_id TEXT NOT NULL DEFAULT '',status TEXT NOT NULL DEFAULT 'issued')`,
	`CREATE TABLE IF NOT EXISTS app_staff_usage(month TEXT NOT NULL,app_id TEXT NOT NULL,tenant TEXT NOT NULL,used INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(month,app_id,tenant))`,
	`CREATE TABLE IF NOT EXISTS app_staff_api_pause(app_id TEXT NOT NULL,tenant TEXT NOT NULL,until_at INTEGER NOT NULL,PRIMARY KEY(app_id,tenant))`,
	`CREATE TABLE IF NOT EXISTS app_staff_api_limits(app_id TEXT NOT NULL,tenant TEXT NOT NULL,endpoint TEXT NOT NULL,until_ms INTEGER NOT NULL,PRIMARY KEY(app_id,tenant,endpoint))`,
	`CREATE TABLE IF NOT EXISTS app_staff_external(id TEXT PRIMARY KEY,app_id TEXT NOT NULL,tenant TEXT NOT NULL,kind TEXT NOT NULL,booking_id TEXT NOT NULL,member_id TEXT NOT NULL,generation TEXT NOT NULL,body TEXT NOT NULL,remote_id TEXT NOT NULL DEFAULT '',create_token TEXT NOT NULL,create_body TEXT NOT NULL DEFAULT '',synced_body TEXT NOT NULL DEFAULT '',attendee_id TEXT NOT NULL DEFAULT '',status TEXT NOT NULL DEFAULT 'pending',attempts INTEGER NOT NULL DEFAULT 0,next_at INTEGER NOT NULL DEFAULT 0,lease TEXT NOT NULL DEFAULT '',lease_until INTEGER NOT NULL DEFAULT 0,error TEXT NOT NULL DEFAULT '',polled_at INTEGER NOT NULL DEFAULT 0,check_requested INTEGER NOT NULL DEFAULT 0,UNIQUE(app_id,tenant,kind,booking_id,member_id,generation))`,
	`CREATE INDEX IF NOT EXISTS app_staff_external_due ON app_staff_external(status,next_at)`,
	`CREATE INDEX IF NOT EXISTS app_staff_external_booking ON app_staff_external(app_id,tenant,booking_id)`,
	`CREATE INDEX IF NOT EXISTS app_staff_external_poll ON app_staff_external(kind,status,polled_at)`,
	`CREATE TABLE IF NOT EXISTS app_staff_actions(id TEXT PRIMARY KEY,member_id TEXT NOT NULL,generation TEXT NOT NULL,app_revision TEXT NOT NULL,command TEXT NOT NULL,job_id TEXT NOT NULL,expires INTEGER NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS app_staff_action_receipts(id TEXT PRIMARY KEY,member_id TEXT NOT NULL,generation TEXT NOT NULL,app_revision TEXT NOT NULL,message_id TEXT NOT NULL,expires INTEGER NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS app_staff_jobs(id TEXT PRIMARY KEY,logical_key TEXT NOT NULL UNIQUE,member_id TEXT NOT NULL,generation TEXT NOT NULL,app_revision TEXT NOT NULL,body TEXT NOT NULL,message_id TEXT NOT NULL DEFAULT '',status TEXT NOT NULL DEFAULT 'pending',attempts INTEGER NOT NULL DEFAULT 0,next_at INTEGER NOT NULL DEFAULT 0,error TEXT NOT NULL DEFAULT '',updated_at INTEGER NOT NULL)`,
	`CREATE INDEX IF NOT EXISTS app_staff_jobs_due ON app_staff_jobs(status,next_at)`,
	`CREATE TABLE IF NOT EXISTS app_staff_limits(identity TEXT PRIMARY KEY,window INTEGER NOT NULL,count INTEGER NOT NULL)`,
}

func migrateStaffDelivery(tx *sql.Tx) error {
	var identityColumn int
	if err := tx.QueryRow("SELECT count(*) FROM pragma_table_info('app_staff_bindings') WHERE name='auth_mode'").Scan(&identityColumn); err != nil {
		return err
	}
	if identityColumn == 0 {
		if _, err := tx.Exec("ALTER TABLE app_staff_bindings ADD COLUMN auth_mode TEXT NOT NULL DEFAULT 'account'"); err != nil {
			return err
		}
	}
	for _, column := range []struct{ name, definition string }{{"delivery_token", "TEXT NOT NULL DEFAULT ''"}, {"delivery_until", "INTEGER NOT NULL DEFAULT 0"}} {
		var count int
		if err := tx.QueryRow("SELECT count(*) FROM pragma_table_info('app_staff_jobs') WHERE name=?", column.name).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			if _, err := tx.Exec("ALTER TABLE app_staff_jobs ADD COLUMN " + column.name + " " + column.definition); err != nil {
				return err
			}
		}
	}
	return nil
}

func staffBusinessInput(r M) M {
	// Server-owned business history; restoration validates size and known kinds.
	kind := one(r["kind"], "request", "audit", "rotation")
	if len(jsonText(r)) > 200000 {
		fail(400, "协作业务记录过大")
	}
	out := clone(r)
	out["kind"] = kind
	if kind == "request" {
		out["ownerId"] = txt(r["ownerId"], 64, true)
		out["approverId"] = txt(r["approverId"], 64, true)
		out["status"] = one(r["status"], "draft", "pending", "approved", "rejected", "withdrawn")
		out["booking"] = bookingInput(obj(r["booking"]))
		out["version"] = txt(r["version"], 64, true)
	}
	return out
}
