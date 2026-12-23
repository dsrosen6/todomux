package sqlite

// OpenWithMigrations is Open with a migration set other than the embedded
// one, in a directory that exists, so tests can simulate upgrades.
var OpenWithMigrations = open
