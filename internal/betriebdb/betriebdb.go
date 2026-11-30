// Package betriebdb ist der Betriebsspeicher (SPEC.md 21.1, Zeile „Betrieb“):
// Ereignisse, Jobs, Minutenmetriken, Festplattenschutz, Reservierungen,
// Benachrichtigungen und Einstellungen in einer eigenen SQLite-Datenbank.
//
// Schreiben dürfen nur Root-Prozesse: der Systembroker (für alle Dienste, nach
// strenger Prüfung) und der Jobausführer. Die Datei liegt in einem
// Root-Verzeichnis (0700); so kann der Betriebsspeicher auch die für root
// reservierten Blöcke des Dateisystems nutzen, die für Nutzdaten der
// unprivilegierten Dienste nie frei sind (SPEC.md 19.2: fester Bereich nur für
// Betriebsmeldungen).
package betriebdb

import (
	"database/sql"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sqlitex"
)

// Pfade des Betriebsspeichers.
const (
	Dir  = "/var/lib/familienwoelkchen-betrieb"
	Path = Dir + "/betrieb.db"
)

// Migrations sind die versionierten Schemaschritte. Schritt 1 stammt aus S2
// und bleibt unverändert, damit bestehende Datenbanken weiterlaufen.
var Migrations = []string{
	`CREATE TABLE schema_version (version INTEGER NOT NULL);
	CREATE TABLE event (
		id INTEGER PRIMARY KEY,
		code TEXT NOT NULL CHECK (length(code) <= 64),
		component TEXT NOT NULL CHECK (length(component) <= 16),
		severity TEXT NOT NULL CHECK (severity IN ('hinweis', 'warnung', 'problem')),
		first_seen INTEGER NOT NULL,
		last_seen INTEGER NOT NULL,
		count INTEGER NOT NULL,
		resolved_at INTEGER
	);
	CREATE INDEX event_open ON event (code, component) WHERE resolved_at IS NULL;
	CREATE INDEX event_last ON event (last_seen);`,

	// S3: Allowlist-Parameter an Ereignissen, Jobs, Metriken, Platte,
	// Reservierungen, Benachrichtigungen, Einstellungen.
	`ALTER TABLE event ADD COLUMN param TEXT NOT NULL DEFAULT '' CHECK (length(param) <= 32);
	DROP INDEX event_open;
	CREATE INDEX event_open ON event (code, component, param) WHERE resolved_at IS NULL;

	CREATE TABLE job (
		id INTEGER PRIMARY KEY,
		kind TEXT NOT NULL CHECK (length(kind) <= 32),
		component TEXT NOT NULL CHECK (length(component) <= 16),
		state TEXT NOT NULL CHECK (state IN ('queued','preflight','running','verifying','succeeded','failed',
			'cancel_requested','cancelled','rolling_back','rolled_back')),
		origin TEXT NOT NULL CHECK (origin IN ('admin','root','zeitplan')),
		step_index INTEGER NOT NULL DEFAULT 0,
		step_count INTEGER NOT NULL DEFAULT 0,
		progress INTEGER NOT NULL DEFAULT -1 CHECK (progress BETWEEN -1 AND 1000),
		cancellable INTEGER NOT NULL DEFAULT 1,
		checkpoint TEXT NOT NULL DEFAULT '' CHECK (length(checkpoint) <= 32),
		safe_error_code TEXT NOT NULL DEFAULT '' CHECK (length(safe_error_code) <= 64),
		result TEXT NOT NULL DEFAULT '' CHECK (length(result) <= 65536),
		created_at INTEGER NOT NULL,
		started_at INTEGER,
		heartbeat_at INTEGER,
		finished_at INTEGER
	);
	CREATE INDEX job_state ON job (state);
	CREATE INDEX job_created ON job (created_at);

	CREATE TABLE metric_minute (
		minute INTEGER PRIMARY KEY,
		cpu_permille INTEGER NOT NULL CHECK (cpu_permille BETWEEN 0 AND 1000),
		ram_permille INTEGER NOT NULL CHECK (ram_permille BETWEEN 0 AND 1000),
		seconds INTEGER NOT NULL CHECK (seconds BETWEEN 1 AND 60)
	);

	CREATE TABLE reservation (
		id INTEGER PRIMARY KEY,
		purpose TEXT NOT NULL CHECK (length(purpose) <= 32),
		bytes INTEGER NOT NULL CHECK (bytes > 0),
		created_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL
	);

	CREATE TABLE notification (
		event_code TEXT NOT NULL CHECK (length(event_code) <= 64),
		component TEXT NOT NULL CHECK (length(component) <= 16),
		param TEXT NOT NULL DEFAULT '' CHECK (length(param) <= 32),
		last_sent_at INTEGER,
		last_attempt_at INTEGER,
		recipient_state TEXT NOT NULL CHECK (length(recipient_state) <= 32),
		PRIMARY KEY (event_code, component, param)
	);

	CREATE TABLE setting (
		key TEXT PRIMARY KEY CHECK (length(key) <= 64),
		value TEXT NOT NULL CHECK (length(value) <= 4096),
		updated_at INTEGER NOT NULL
	);`,
}

// Open öffnet den Betriebsspeicher und bringt das Schema auf den neuesten Stand.
func Open(path string) (*sql.DB, error) {
	db, err := sqlitex.Open(path)
	if err != nil {
		return nil, err
	}
	if err := sqlitex.Migrate(db, Migrations); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
