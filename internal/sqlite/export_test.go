package sqlite

// OpenWithMigrations is Open with a migration set other than the embedded
// one, so tests can simulate upgrades.
var OpenWithMigrations = open
