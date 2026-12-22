// limits.go holds every limit and tunable of the web server in one
// place: sessions, login throttling, credentials, storage quota, request
// caps, HTTP timeouts and the smallest screen the apps start on. Each name says which area owns it (Session…,
// Login…, Password…, Username…, FileName…, File…, Folder…, HTTP…). The rules for
// usernames and file names are in web/names.

package web

import "time"

// ---- sessions ----

const (
	// SessionIdle is how long a session lasts without a request; each
	// request moves its end this far ahead (up to SessionMaxAge).
	SessionIdle = 60 * time.Minute

	// SessionMaxAge is the most a session lasts however busy it is: after
	// it, the user logs in again.
	SessionMaxAge = 12 * time.Hour

	// SessionTokenBytes is the number of random bytes in a session token
	// (256 bits). The database keeps only the token's SHA-256.
	SessionTokenBytes = 32

	// SessionCleanupEvery is how often expired sessions and old login
	// attempts are deleted.
	SessionCleanupEvery = 10 * time.Minute

	// SessionIdleWarning is how long before an idle logout the pages warn
	// (static/idle.js): after SessionIdle without a key press, click or
	// touch in any of the user's tabs, the page logs out.
	SessionIdleWarning = 2 * time.Minute

	// SessionKeepAliveEvery is how often a page that is being used (but
	// isn't otherwise talking to the server, as while typing in the app)
	// tells the server so, keeping the session from ending under it.
	SessionKeepAliveEvery = 5 * time.Minute
)

// ---- login throttling (per username) ----

const (
	// LoginSoftAttempts failed logins within LoginSoftWindow make the
	// next one wait until LoginSoftWindow has passed since the last.
	LoginSoftAttempts = 3

	// LoginSoftWindow is the short throttling window.
	LoginSoftWindow = 30 * time.Second

	// LoginHardAttempts failed logins within LoginHardWindow make the
	// next one wait until LoginHardWindow has passed since the last.
	LoginHardAttempts = 6

	// LoginHardWindow is the long throttling window.
	LoginHardWindow = 5 * time.Minute

	// LoginAttemptRetention is how long login attempts are kept (for
	// throttling and for looking into break-in attempts).
	LoginAttemptRetention = 24 * time.Hour
)

// ---- credentials ----

const (
	// PasswordMinLength is the fewest characters a password may have.
	PasswordMinLength = 12

	// PasswordMaxBytes is the most bytes a password may have: bcrypt
	// ignores everything past 72, so longer ones are refused rather than
	// silently cut.
	PasswordMaxBytes = 72

	// PasswordHashCost is the bcrypt cost of stored password hashes
	// (2¹² rounds, about a quarter second on a small server).
	PasswordHashCost = 12

	// UsernameMaxLength is the most characters a username may have
	// (usernames are ASCII, so also the most bytes).
	UsernameMaxLength = 64
)

// ---- storage ----

const (
	// DefaultUserQuotaBytes is the server storage each new user gets for
	// documents: 1 GiB, counting every file in the user's folder.
	DefaultUserQuotaBytes = 1 << 30

	// FileMaxBytes is the largest document that may be stored, whatever
	// the quota left: 256 MiB.
	FileMaxBytes = 256 << 20

	// FileNameMaxLength is the most characters a stored document's name
	// may have, extension included (names are ASCII, so also the most
	// bytes). The other file-name rules are in web/names.
	FileNameMaxLength = 64

	// FolderMaxDepth is how deep a user's folders may nest: a document
	// may sit at most this many folders down ("A/B/C/D/Budget.xlsx").
	// Folder names follow the file-name rules (web/names).
	FolderMaxDepth = 4

	// FolderMaxCount is the most folders a user may have in all. Folders
	// take no quota of their own, so this keeps their number in check.
	FolderMaxCount = 1000

	// RecentMaxBytes is the largest recent-files list (the apps' File →
	// Recent, kept per user on the server) that may be stored. A full
	// list of 50 entries is a few KiB.
	RecentMaxBytes = 64 << 10

	// ProofingMaxBytes is the largest proofing file (the spelling
	// settings and the words a user added to the dictionary, kept per
	// user on the server) that may be stored: what the apps send at
	// most (limits.ProofRemoteMaxBytes in common/limits), room for the
	// 100,000 words a dictionary may have.
	ProofingMaxBytes = 4 << 20

	// AppearanceMaxBytes is the largest body PUT /api/appearance reads:
	// {"mode": "light"} is about 20 bytes.
	AppearanceMaxBytes = 1 << 10

	// FileUploadTimeout is how long a client has to send one document
	// (an upload, or a save from the app). It replaces HTTPReadTimeout
	// for those requests: a big file on a slow connection takes minutes.
	FileUploadTimeout = 10 * time.Minute
)

// ---- devices ----

const (
	// AppMinScreenShortSide is the shortest screen side (CSS pixels) on
	// which the apps start (static/app.js): tablets — every iPad (744 and
	// up), a foldable's inner screen — open them; phones (440 at most)
	// get a message instead, as the apps aren't made for screens that
	// small. It is the device's screen, not the window, so a narrow
	// window on a computer still works.
	AppMinScreenShortSide = 600
)

// ---- database ----

// DBBusyTimeout is how long a database statement waits for a lock held by
// another connection before failing.
const DBBusyTimeout = 10 * time.Second

// ---- HTTP ----

const (
	// HTTPFormMaxBytes caps the body of a form post (login, user admin).
	HTTPFormMaxBytes = 64 << 10

	// HTTPReadHeaderTimeout is how long a client has to send its request
	// headers.
	HTTPReadHeaderTimeout = 10 * time.Second

	// HTTPReadTimeout is how long a client has to send a whole request
	// (but see FileUploadTimeout).
	HTTPReadTimeout = 30 * time.Second

	// HTTPWriteTimeout is how long a response may take to go out. It is
	// long because the WebAssembly client is tens of megabytes and may go
	// to a slow connection.
	HTTPWriteTimeout = 10 * time.Minute

	// HTTPIdleTimeout is how long an idle keep-alive connection stays open.
	HTTPIdleTimeout = 2 * time.Minute

	// HTTPShutdownGrace is how long a stopping server waits for requests
	// in flight to finish.
	HTTPShutdownGrace = 15 * time.Second
)
