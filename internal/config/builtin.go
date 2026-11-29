package config

// The owned wall rows another package reads by name.
const (
	// StateDirKey names the state directory.
	StateDirKey = "DUBPLATE_STATE_DIR"
	// AdminEmailKey names the operator's address.
	AdminEmailKey = "DUBPLATE_ADMIN_EMAIL"
)

const (
	libraryRootKey = "DUBPLATE_LIBRARY_ROOT"
	siteNameKey    = "DUBPLATE_SITE_NAME"
)

// ownedWall is the wall's required-now rows. The identity selector's
// row, DUBPLATE_IDENTITY_SOURCE, is registered by internal/auth rather
// than here: this package names no key that belongs to another package.
var ownedWall = []KeyDecl{
	{
		Key:         libraryRootKey,
		Description: "the directory tree that holds the music library",
		Sensitivity: Sensitive,
	},
	{
		Key:         StateDirKey,
		Description: "the directory that holds the server's persistent state: the store, the auth records, and the snapshots",
		Sensitivity: Sensitive,
	},
	{
		Key:         siteNameKey,
		Description: "the name the server shows members and puts in the mail it sends",
		Sensitivity: NotSensitive,
	},
	{
		Key: AdminEmailKey,
		Description: "the operator's address: install seeds the first admin from it with member add, " +
			"it grants no authority at runtime, and it is the contact the music metadata lookups send",
		Sensitivity: Sensitive,
	},
}

// reservedClasses groups every DUBPLATE_* name that belongs to a
// capability not yet built. A name absent from every class here and
// from [supersededKeys] classifies as unknown.
var reservedClasses = []ReservedClass{
	{
		// Admission, tagging, layout, and collection routing own the
		// directories a session moves through once intake has accepted
		// it.
		Name: "pipeline",
		Keys: []string{
			"DUBPLATE_INBOX_DIR",
			"DUBPLATE_QUARANTINE_DIR",
		},
	},
	{
		Name: "monitoring",
		Keys: []string{
			"DUBPLATE_PING_IMPORT_URL",
			"DUBPLATE_PING_BACKUP_URL",
			"DUBPLATE_PING_DISK_URL",
		},
	},
	{
		Name: "decision and review queues",
		Keys: []string{
			"DUBPLATE_REVIEW_DIR",
		},
	},
}

// supersededKeys maps a pre-pivot DUBPLATE_* name with no meaning in
// the greenfield wall to the message [wall.rejectNamespace] reports:
// the renamed key that replaces it, or, for a capability the
// greenfield server drops outright, that it retired with no
// successor.
var supersededKeys = map[string]string{
	"DUBPLATE_LIBRARY_DIR":          "renamed to DUBPLATE_LIBRARY_ROOT",
	"DUBPLATE_SERVE_SITE_NAME":      "renamed to DUBPLATE_SITE_NAME",
	"DUBPLATE_ACCESS_TEAM_DOMAIN":   "retired: dubplate delegates sign-in to no external service",
	"DUBPLATE_ACCESS_AUD":           "retired: dubplate delegates sign-in to no external service",
	"DUBPLATE_PUBLIC_NAVIDROME_URL": "retired: dubplate integrates with no external streamer",
	"DUBPLATE_CONTRIBUTORS_FILE": "retired: members live in the store; add the first " +
		"admin with dubplate-server member add ADDRESS --admin",
	"DUBPLATE_REJECT_EMAIL_TEMPLATE": "retired: reject copy is a code contract in " +
		"internal/reject, not a config-supplied template",
	"DUBPLATE_BEETS_CONFIG": "retired: the greenfield server never embeds beets",
	"DUBPLATE_BEETS_DB":     "retired: the greenfield server never embeds beets",
	"DUBPLATE_NAVIDROME_DB": "retired: dubplate integrates with no external streamer",
	"DUBPLATE_TUNNEL_TOKEN": "retired: only the incumbent stack's cloudflared " +
		"read this, and that stack is gone; dubplate-server never does",
	"DUBPLATE_R2_ACCOUNT_ID": "superseded by DUBPLATE_BACKUP_REMOTE; configure the remote " +
		"in rclone's RCLONE_CONFIG_<NAME>_* environment form",
	"DUBPLATE_R2_BUCKET": "superseded by DUBPLATE_BACKUP_REMOTE; configure the remote " +
		"in rclone's RCLONE_CONFIG_<NAME>_* environment form",
	"DUBPLATE_R2_REMOTE": "superseded by DUBPLATE_BACKUP_REMOTE; configure the remote " +
		"in rclone's RCLONE_CONFIG_<NAME>_* environment form",
	"DUBPLATE_R2_ACCESS_KEY_ID": "superseded by DUBPLATE_BACKUP_REMOTE; configure the remote " +
		"in rclone's RCLONE_CONFIG_<NAME>_* environment form",
	"DUBPLATE_R2_SECRET_ACCESS_KEY": "superseded by DUBPLATE_BACKUP_REMOTE; configure the remote " +
		"in rclone's RCLONE_CONFIG_<NAME>_* environment form",
	"DUBPLATE_BACKUP_STAGING": "superseded: backup staging now lives in the store leaf " +
		"under DUBPLATE_STATE_DIR",
}
