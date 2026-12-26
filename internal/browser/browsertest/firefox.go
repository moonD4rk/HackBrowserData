package browsertest

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/crypto"
)

// firefoxProfiles cover both key paths: home opens with its second key candidate, work with its only one.
var firefoxProfiles = []struct {
	dir        string
	label      string
	start      time.Time
	globalSalt []byte
	keys       [][]byte
}{
	{
		dir: "abcd1234.default-release", label: "home", start: time.Date(2024, 3, 1, 9, 0, 0, 0, time.UTC),
		globalSalt: []byte("home-global-salt-20b"),
		keys:       [][]byte{[]byte("home-3des-key-0123456789"), []byte("home-aes256-key-0123456789abcdef")},
	},
	{
		dir: "wxyz5678.work", label: "work", start: time.Date(2024, 6, 1, 9, 0, 0, 0, time.UTC),
		globalSalt: []byte("work-global-salt-20b"),
		keys:       [][]byte{[]byte("work-3des-key-0123456789")},
	},
}

var firefoxKeyID = []byte{0xf8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}

var (
	oidPBES2          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 5, 13}
	oidPBKDF2         = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 5, 12}
	oidHMACWithSHA256 = asn1.ObjectIdentifier{1, 2, 840, 113549, 2, 9}
	oidAES256CBC      = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 1, 42}
	oidDESEDE3CBC     = asn1.ObjectIdentifier{1, 2, 840, 113549, 3, 7}
)

func WriteFirefoxUserDataDir(t *testing.T, profilesDir string) {
	t.Helper()
	writeFile(t, filepath.Join(profilesDir, "profiles.ini"), "[General]\nStartWithLastProfile=1\n")
	writeFile(t, filepath.Join(profilesDir, "Crash Reports", "InstallTime20240101000000"), "1704067200")
	for _, fixtureProfile := range firefoxProfiles {
		noPassword := nssPasswordKey(fixtureProfile.globalSalt, nil)
		writeFirefoxProfile(t, filepath.Join(profilesDir, fixtureProfile.dir), fixtureProfile.label+".firefox.test", fixtureProfile.start,
			fixtureProfile.globalSalt, noPassword, fixtureProfile.keys)
	}
	home := firefoxProfiles[0]
	writeFirefoxOriginStorage(t, filepath.Join(profilesDir, home.dir), home.label+".firefox.test")
}

// writeFirefoxOriginStorage makes the profile an upgraded one, whose webappsstore.sqlite is an outdated copy.
func writeFirefoxOriginStorage(t *testing.T, dir, site string) {
	t.Helper()
	originDir := filepath.Join(dir, "storage", "default", "https+++app."+site)
	writeSQLite(t, filepath.Join(originDir, "ls", "data.sqlite"), firefoxOriginDatabaseSchema, firefoxOriginStorageSchema,
		fmt.Sprintf(`INSERT INTO database (origin) VALUES ('https://app.%s')`, site),
		insertFirefoxOriginStorage("greeting", "café au lait"),
		insertFirefoxOriginStorage("言語", "日本語"),
		`PRAGMA user_version = 80`,
	)
	writeSQLite(t, filepath.Join(originDir, "idb", "1.sqlite"), `CREATE TABLE object_data (data BLOB)`)
	writeSQLite(t, filepath.Join(dir, "storage", "ls-archive.sqlite"), firefoxWebappsstoreSchema,
		insertFirefoxStorage(firefoxOriginKey("http", "shop."+site, 8080), "cart", `{"items":2}`),
	)
}

// WriteFirefoxPrimaryPasswordProfile writes one profile at dir whose key4.db opens only with password.
func WriteFirefoxPrimaryPasswordProfile(t *testing.T, dir string, globalSalt, password []byte, keys [][]byte) {
	t.Helper()
	passwordKey := nssPasswordKey(globalSalt, password)
	writeFirefoxProfile(t, dir, "pw.firefox.test", time.Unix(1704067200, 0).UTC(), globalSalt, passwordKey, keys)
}

// WriteFirefoxLoginsDB adds a logins.db to the profile at dir, and its key to the key4.db there, which opens with password.
// Firefox lists three of its logins: a new one, one changed since the last sync, and one that is only synced.
func WriteFirefoxLoginsDB(t *testing.T, dir string, globalSalt, password []byte) {
	t.Helper()
	key := []byte("logins-db-aes256-key-0123456789a")
	writeSQLite(t, filepath.Join(dir, "key4.db"), fmt.Sprintf(
		`INSERT INTO nssPrivate (id, a3, a11, a102) VALUES (100, CAST('as-logins-key' AS BLOB), x'%x', x'010203')`,
		encryptFirefoxPBES2(t, nssPasswordKey(globalSalt, password), "logins.db/key", key)))

	const local = `INSERT INTO loginsL (guid, origin, formActionOrigin, secFields, timeCreated, timePasswordChanged, is_deleted)
		VALUES ('%s', '%s', '%s', '%s', %d, 0, %d)`
	const synced = `INSERT INTO loginsM (guid, origin, httpRealm, secFields, timeCreated, timePasswordChanged, server_modified, is_overridden)
		VALUES ('%s', '%s', 'Staff only', '%s', %d, 0, 0, %d)`
	writeSQLite(t, filepath.Join(dir, "logins.db"),
		fmt.Sprintf(firefoxLoginsSchema, "loginsL", "local_modified INTEGER, is_deleted TINYINT NOT NULL DEFAULT 0, sync_status TINYINT NOT NULL DEFAULT 0"),
		fmt.Sprintf(firefoxLoginsSchema, "loginsM", "server_modified INTEGER NOT NULL, is_overridden TINYINT NOT NULL DEFAULT 0, enc_unknown_fields TEXT"),
		fmt.Sprintf(local, "new", "https://new.test", "https://login.new.test", sealFirefoxLogin(t, key, "alice", `pä"ss`), 1700000000000, 0),
		fmt.Sprintf(local, "changed", "https://changed.test", "", sealFirefoxLogin(t, key, "bob", "new password"), 1700000001000, 0),
		fmt.Sprintf(local, "deleted", "https://deleted.test", "", "", 1700000002000, 1),
		fmt.Sprintf(synced, "changed", "https://changed.test", sealFirefoxLogin(t, key, "bob", "old password"), 1700000001000, 1),
		fmt.Sprintf(synced, "synced", "https://synced.test", sealFirefoxLogin(t, key, "carol", "synced password"), 1700000003000, 0),
	)
}

// sealFirefoxLogin returns a login as a compact JWE that is encrypted with key directly.
func sealFirefoxLogin(t *testing.T, key []byte, username, password string) string {
	t.Helper()
	login, err := json.Marshal(map[string]string{"u": username, "p": password})
	require.NoError(t, err)
	block, err := aes.NewCipher(key)
	require.NoError(t, err)
	aead, err := cipher.NewGCM(block)
	require.NoError(t, err)

	encode := base64.RawURLEncoding.EncodeToString
	header := encode([]byte(`{"alg":"dir","enc":"A256GCM"}`))
	nonce := firefoxBytes(username+password, aead.NonceSize())
	sealed := aead.Seal(nil, nonce, login, []byte(header))
	tagStart := len(sealed) - aead.Overhead()
	return strings.Join([]string{header, "", encode(nonce), encode(sealed[:tagStart]), encode(sealed[tagStart:])}, ".")
}

func writeFirefoxProfile(t *testing.T, dir, site string, start time.Time, globalSalt, passwordKey []byte, keys [][]byte) {
	t.Helper()
	micros := func(offset time.Duration) int64 { return start.Add(offset).UnixMicro() }
	millis := func(offset time.Duration) int64 { return start.Add(offset).UnixMilli() }
	seconds := func(offset time.Duration) int64 { return start.Add(offset).Unix() }
	link := func(host, path string) string { return "https://" + host + "." + site + path }
	day := 24 * time.Hour

	key4Statements := []string{
		firefoxMetaDataSchema,
		firefoxNSSPrivateSchema,
		fmt.Sprintf(`INSERT INTO metaData (id, item1, item2) VALUES ('password', x'%x', x'%x')`,
			globalSalt, encryptFirefoxPBES2(t, passwordKey, site+"/password-check", []byte("password-check"))),
	}
	for i, key := range keys {
		key4Statements = append(key4Statements, fmt.Sprintf(`INSERT INTO nssPrivate (id, a11, a102) VALUES (%d, x'%x', x'%x')`,
			i+1, encryptFirefoxPBES2(t, passwordKey, fmt.Sprintf("%s/key-%d", site, i), key), firefoxKeyID))
	}
	writeSQLite(t, filepath.Join(dir, "key4.db"), key4Statements...)

	loginKey := keys[len(keys)-1]
	encrypt := func(field, plaintext string) string {
		return encryptFirefoxLogin(t, loginKey, site+"/"+field, plaintext)
	}
	writeFile(t, filepath.Join(dir, "logins.json"), fmt.Sprintf(firefoxLoginsJSON, site,
		encrypt("1/username", "alice"), encrypt("1/password", "correct-horse-battery-staple"), millis(time.Hour+250*time.Millisecond),
		encrypt("2/username", "alice@"+site), encrypt("2/password", `pa,ss"word`), millis(2*time.Hour),
		encrypt("3/username", "alice"), encrypt("3/password", "pässwörd"), millis(90*time.Minute),
	))

	domain := "." + site
	writeSQLite(t, filepath.Join(dir, "cookies.sqlite"), firefoxCookiesSchema,
		insertFirefoxCookie("SID", "sid-"+site, domain, "/", seconds(365*day), micros(10*time.Minute+123456*time.Microsecond), 1, 1, 1),
		insertFirefoxCookie("prefs", "theme=dark", "www."+site, "/settings", seconds(30*day), micros(20*time.Minute), 0, 0, 2),
		insertFirefoxCookie("tracker", "opt-out", domain, "/", seconds(730*day), micros(30*time.Minute), 1, 0, 0),
		insertFirefoxCookie("session", "ephemeral", "app."+site, "/", 0, micros(40*time.Minute), 1, 1, 256),
	)

	writeSQLite(t, filepath.Join(dir, "places.sqlite"),
		firefoxPlacesSchema, firefoxBookmarksSchema, firefoxAnnoAttributesSchema, firefoxAnnosSchema,
		insertFirefoxPlace(1, link("www", "/"), "Home", 42, micros(3*time.Hour)),
		insertFirefoxPlace(2, link("docs", "/guide?q=go&lang=en"), `Guide, "quoted" & <b>bold</b>`, 7, micros(4*time.Hour)),
		insertFirefoxPlace(3, link("news", "/ja"), "ニュース", 3, micros(5*time.Hour)),
		insertFirefoxPlace(4, link("docs", "/"), "Docs", 0, 0),
		insertFirefoxPlace(5, link("news", "/long-read"), "Long read", 1, micros(9*time.Hour)),
		insertFirefoxPlace(6, link("files", "/report.pdf"), "", 1, micros(6*time.Hour)),
		insertFirefoxPlace(7, link("files", "/archive.tar.gz"), "", 1, micros(7*time.Hour)),
		insertFirefoxPlace(8, link("shop", "/menu"), "Café menu", 2, micros(10*time.Hour)),
		insertFirefoxPlace(9, link("files", "/setup.exe"), "", 1, micros(7*time.Hour+30*time.Minute)),

		insertFirefoxBookmark(1, 2, 0, 0, 0, "", "root________", micros(0)),
		insertFirefoxBookmark(2, 2, 0, 1, 0, "menu", "menu________", micros(0)),
		insertFirefoxBookmark(3, 2, 0, 1, 1, "toolbar", "toolbar_____", micros(0)),
		insertFirefoxBookmark(4, 2, 0, 1, 2, "tags", "tags________", micros(0)),
		insertFirefoxBookmark(5, 2, 0, 1, 3, "unfiled", "unfiled_____", micros(0)),
		insertFirefoxBookmark(6, 2, 0, 1, 4, "mobile", "mobile______", micros(0)),
		insertFirefoxBookmark(7, 1, 4, 3, 0, "Docs", "bookmark0007", micros(8*time.Hour)),
		insertFirefoxBookmark(8, 2, 0, 3, 1, "Reading", "folder000008", micros(0)),
		insertFirefoxBookmark(9, 1, 5, 8, 0, "Long read <with> & tags", "bookmark0009", micros(9*time.Hour)),
		insertFirefoxBookmark(10, 3, 0, 3, 2, "", "separator010", micros(0)),
		insertFirefoxBookmark(11, 1, 8, 2, 0, "Café menu", "bookmark0011", micros(10*time.Hour)),
		insertFirefoxBookmark(12, 1, 1, 5, 0, "", "bookmark0012", micros(11*time.Hour)),

		`INSERT INTO moz_anno_attributes (id, name) VALUES (1, 'downloads/destinationFileURI'), (2, 'downloads/metaData')`,
		insertFirefoxAnno(6, 1, "file:///C:/Users/alice/Downloads/report.pdf", micros(6*time.Hour)),
		insertFirefoxAnno(6, 2, fmt.Sprintf(`{"state":1,"deleted":false,"endTime":%d,"fileSize":52344}`,
			millis(6*time.Hour+3*time.Second)), micros(6*time.Hour)),
		insertFirefoxAnno(7, 1, "file:///home/alice/Downloads/archive.tar.gz", micros(7*time.Hour)),
		insertFirefoxAnno(7, 2, fmt.Sprintf(`{"state":1,"deleted":false,"endTime":%d,"fileSize":1048576}`,
			millis(7*time.Hour+time.Minute)), micros(7*time.Hour)),
		insertFirefoxAnno(9, 1, "file:///Users/alice/Downloads/setup.exe", micros(7*time.Hour+30*time.Minute)),
	)

	writeFile(t, filepath.Join(dir, "extensions.json"), firefoxExtensionsJSON)

	writeSQLite(t, filepath.Join(dir, "webappsstore.sqlite"), firefoxWebappsstoreSchema,
		insertFirefoxStorage(firefoxOriginKey("https", "app."+site, 443), "greeting", "café"),
		insertFirefoxStorage(firefoxOriginKey("https", "app."+site, 443), "言語", "日本語"),
		insertFirefoxStorage(firefoxOriginKey("http", "shop."+site, 8080), "cart", `{"items":2}`),
	)
}

// EncryptFirefoxPasswordCheck is the marker key4.db keeps, which opens only with the primary password; nil means none.
func EncryptFirefoxPasswordCheck(t *testing.T, globalSalt, password []byte) []byte {
	t.Helper()
	return encryptFirefoxPBES2(t, nssPasswordKey(globalSalt, password), "password-check", []byte("password-check"))
}

// nssPasswordKey hashes as NSS does: SHA-384 for the 48-byte salt of a newly set primary password, else SHA-1.
func nssPasswordKey(globalSalt, password []byte) []byte {
	salted := append(append([]byte(nil), globalSalt...), password...)
	if len(globalSalt) == sha512.Size384 {
		sum := sha512.Sum384(salted)
		return sum[:]
	}
	sum := sha1.Sum(salted)
	return sum[:]
}

type firefoxPBES2 struct {
	Algorithm struct {
		OID    asn1.ObjectIdentifier
		Params struct {
			KDF struct {
				OID    asn1.ObjectIdentifier
				Params struct {
					Salt       []byte
					Iterations int
					KeyLength  int
					PRF        struct{ OID asn1.ObjectIdentifier }
				}
			}
			Cipher struct {
				OID asn1.ObjectIdentifier
				IV  []byte
			}
		}
	}
	Ciphertext []byte
}

func encryptFirefoxPBES2(t *testing.T, passwordKey []byte, seed string, plaintext []byte) []byte {
	t.Helper()
	var pbe firefoxPBES2
	pbe.Algorithm.OID = oidPBES2
	kdf := &pbe.Algorithm.Params.KDF
	kdf.OID = oidPBKDF2
	kdf.Params.Salt = firefoxBytes(seed+"/salt", 32)
	kdf.Params.Iterations = 1
	kdf.Params.KeyLength = 32
	kdf.Params.PRF.OID = oidHMACWithSHA256
	pbe.Algorithm.Params.Cipher.OID = oidAES256CBC
	pbe.Algorithm.Params.Cipher.IV = firefoxBytes(seed+"/iv", 14)
	key := crypto.PBKDF2Key(passwordKey, kdf.Params.Salt, kdf.Params.Iterations, kdf.Params.KeyLength, sha256.New)
	iv := append([]byte{0x04, 0x0e}, pbe.Algorithm.Params.Cipher.IV...) // Firefox encrypts with the IV's ASN.1 header in front
	pbe.Ciphertext = EncryptAESCBC(t, key, iv, plaintext)
	encoded, err := asn1.Marshal(pbe)
	require.NoError(t, err)
	return encoded
}

type firefoxLoginPBE struct {
	KeyID  []byte
	Cipher struct {
		OID asn1.ObjectIdentifier
		IV  []byte
	}
	Ciphertext []byte
}

func encryptFirefoxLogin(t *testing.T, key []byte, seed, plaintext string) string {
	t.Helper()
	pbe := firefoxLoginPBE{KeyID: firefoxKeyID}
	if len(key) == 24 {
		pbe.Cipher.OID = oidDESEDE3CBC
		pbe.Cipher.IV = firefoxBytes(seed, 8)
		pbe.Ciphertext = EncryptDES3CBC(t, key, pbe.Cipher.IV, []byte(plaintext))
	} else {
		pbe.Cipher.OID = oidAES256CBC
		pbe.Cipher.IV = firefoxBytes(seed, 16)
		pbe.Ciphertext = EncryptAESCBC(t, key, pbe.Cipher.IV, []byte(plaintext))
	}
	encoded, err := asn1.Marshal(pbe)
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(encoded)
}

func firefoxBytes(seed string, length int) []byte {
	sum := sha256.Sum256([]byte(seed))
	return sum[:length]
}

// firefoxOriginKey reverses the host, as webappsstore2 does, so a domain and its subdomains share a key prefix.
func firefoxOriginKey(scheme, host string, port int) string {
	reversed := []byte(host)
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}
	return fmt.Sprintf("%s.:%s:%d", reversed, scheme, port)
}

func firefoxText(text string) string {
	if text == "" {
		return "NULL"
	}
	return "'" + text + "'"
}

func insertFirefoxCookie(name, value, host, path string, expiry, creationTime int64, secure, httpOnly, sameSite int) string {
	return fmt.Sprintf(
		`INSERT INTO moz_cookies (originAttributes, name, value, host, path, expiry, lastAccessed, creationTime,
		 isSecure, isHttpOnly, sameSite, rawSameSite, schemeMap)
		 VALUES ('', '%s', '%s', '%s', '%s', %d, %d, %d, %d, %d, %d, %d, 2)`,
		name, value, host, path, expiry, creationTime, creationTime, secure, httpOnly, sameSite, sameSite,
	)
}

func insertFirefoxPlace(id int, url, title string, visitCount int, lastVisitDate int64) string {
	lastVisit := "NULL"
	if lastVisitDate != 0 {
		lastVisit = fmt.Sprint(lastVisitDate)
	}
	return fmt.Sprintf(
		`INSERT INTO moz_places (id, url, title, rev_host, visit_count, last_visit_date, guid, url_hash)
		 VALUES (%d, '%s', %s, '', %d, %s, 'place%07d', 0)`,
		id, url, firefoxText(title), visitCount, lastVisit, id,
	)
}

func insertFirefoxBookmark(id, bookmarkType, foreignKey, parent, position int, title, guid string, dateAdded int64) string {
	fkValue := "NULL"
	if foreignKey != 0 {
		fkValue = fmt.Sprint(foreignKey)
	}
	return fmt.Sprintf(
		`INSERT INTO moz_bookmarks (id, type, fk, parent, position, title, dateAdded, lastModified, guid)
		 VALUES (%d, %d, %s, %d, %d, %s, %d, %d, '%s')`,
		id, bookmarkType, fkValue, parent, position, firefoxText(title), dateAdded, dateAdded, guid,
	)
}

func insertFirefoxAnno(placeID, attributeID int, content string, dateAdded int64) string {
	return fmt.Sprintf(
		`INSERT INTO moz_annos (place_id, anno_attribute_id, content, flags, expiration, type, dateAdded, lastModified)
		 VALUES (%d, %d, '%s', 0, 4, 3, %d, %d)`,
		placeID, attributeID, content, dateAdded, dateAdded,
	)
}

func insertFirefoxStorage(originKey, key, value string) string {
	return fmt.Sprintf(
		`INSERT INTO webappsstore2 (originAttributes, originKey, scope, key, value) VALUES ('', '%s', '', '%s', '%s')`,
		originKey, key, value,
	)
}

func insertFirefoxOriginStorage(key, value string) string {
	return fmt.Sprintf(
		`INSERT INTO data (key, utf16_length, conversion_type, compression_type, value) VALUES ('%s', 0, 1, 0, x'%x')`, key, value,
	)
}

const firefoxMetaDataSchema = `CREATE TABLE metaData (id PRIMARY KEY UNIQUE ON CONFLICT REPLACE, item1, item2)`

const firefoxNSSPrivateSchema = `CREATE TABLE nssPrivate (id PRIMARY KEY UNIQUE ON CONFLICT ABORT, a3, a11, a102)`

const firefoxLoginsSchema = `CREATE TABLE %s (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	origin TEXT NOT NULL,
	httpRealm TEXT,
	formActionOrigin TEXT,
	usernameField TEXT,
	passwordField TEXT,
	timesUsed INTEGER NOT NULL DEFAULT 0,
	timeCreated INTEGER NOT NULL,
	timeLastUsed INTEGER,
	timePasswordChanged INTEGER NOT NULL,
	timeLastBreachAlertDismissed INTEGER,
	secFields TEXT,
	guid TEXT NOT NULL UNIQUE,
	%s
)`

const firefoxCookiesSchema = `CREATE TABLE moz_cookies (
	id INTEGER PRIMARY KEY,
	originAttributes TEXT NOT NULL DEFAULT '',
	name TEXT,
	value TEXT,
	host TEXT,
	path TEXT,
	expiry INTEGER,
	lastAccessed INTEGER,
	creationTime INTEGER,
	isSecure INTEGER,
	isHttpOnly INTEGER,
	inBrowserElement INTEGER DEFAULT 0,
	sameSite INTEGER DEFAULT 0,
	rawSameSite INTEGER DEFAULT 0,
	schemeMap INTEGER DEFAULT 0,
	isPartitionedAttributeSet INTEGER DEFAULT 0,
	CONSTRAINT moz_uniqueid UNIQUE (name, host, path, originAttributes)
)`

const firefoxPlacesSchema = `CREATE TABLE moz_places (
	id INTEGER PRIMARY KEY,
	url LONGVARCHAR,
	title LONGVARCHAR,
	rev_host LONGVARCHAR,
	visit_count INTEGER DEFAULT 0,
	hidden INTEGER DEFAULT 0 NOT NULL,
	typed INTEGER DEFAULT 0 NOT NULL,
	frecency INTEGER DEFAULT -1 NOT NULL,
	last_visit_date INTEGER,
	guid TEXT,
	foreign_count INTEGER DEFAULT 0 NOT NULL,
	url_hash INTEGER DEFAULT 0 NOT NULL,
	description TEXT,
	preview_image_url TEXT,
	site_name TEXT,
	origin_id INTEGER,
	recalc_frecency INTEGER NOT NULL DEFAULT 0,
	alt_frecency INTEGER,
	recalc_alt_frecency INTEGER NOT NULL DEFAULT 0
)`

const firefoxBookmarksSchema = `CREATE TABLE moz_bookmarks (
	id INTEGER PRIMARY KEY,
	type INTEGER,
	fk INTEGER DEFAULT NULL,
	parent INTEGER,
	position INTEGER,
	title LONGVARCHAR,
	keyword_id INTEGER,
	folder_type TEXT,
	dateAdded INTEGER,
	lastModified INTEGER,
	guid TEXT,
	syncStatus INTEGER NOT NULL DEFAULT 0,
	syncChangeCounter INTEGER NOT NULL DEFAULT 1
)`

const firefoxAnnoAttributesSchema = `CREATE TABLE moz_anno_attributes (
	id INTEGER PRIMARY KEY,
	name VARCHAR(32) UNIQUE NOT NULL
)`

const firefoxAnnosSchema = `CREATE TABLE moz_annos (
	id INTEGER PRIMARY KEY,
	place_id INTEGER NOT NULL,
	anno_attribute_id INTEGER,
	content LONGVARCHAR,
	flags INTEGER DEFAULT 0,
	expiration INTEGER DEFAULT 0,
	type INTEGER DEFAULT 0,
	dateAdded INTEGER DEFAULT 0,
	lastModified INTEGER DEFAULT 0
)`

const firefoxWebappsstoreSchema = `CREATE TABLE webappsstore2 (
	originAttributes TEXT,
	originKey TEXT,
	scope TEXT,
	key TEXT,
	value TEXT
)`

const firefoxOriginDatabaseSchema = `CREATE TABLE database (
	origin TEXT NOT NULL,
	usage INTEGER NOT NULL DEFAULT 0,
	last_vacuum_time INTEGER NOT NULL DEFAULT 0,
	last_analyze_time INTEGER NOT NULL DEFAULT 0,
	last_vacuum_size INTEGER NOT NULL DEFAULT 0
)`

const firefoxOriginStorageSchema = `CREATE TABLE data (
	key TEXT PRIMARY KEY,
	utf16_length INTEGER NOT NULL,
	conversion_type INTEGER NOT NULL,
	compression_type INTEGER NOT NULL,
	last_access_time INTEGER NOT NULL DEFAULT 0,
	value BLOB NOT NULL
)`

const firefoxLoginsJSON = `{
  "nextId": 4,
  "logins": [
    {
      "id": 1,
      "hostname": "https://accounts.%[1]s",
      "httpRealm": null,
      "formSubmitURL": "https://login.%[1]s",
      "usernameField": "username",
      "passwordField": "password",
      "encryptedUsername": "%[2]s",
      "encryptedPassword": "%[3]s",
      "encType": 1,
      "timeCreated": %[4]d,
      "timesUsed": 3
    },
    {
      "id": 2,
      "hostname": "https://shop.%[1]s",
      "httpRealm": null,
      "formSubmitURL": "",
      "usernameField": "email",
      "passwordField": "password",
      "encryptedUsername": "%[5]s",
      "encryptedPassword": "%[6]s",
      "encType": 1,
      "timeCreated": %[7]d,
      "timesUsed": 1
    },
    {
      "id": 3,
      "hostname": "https://intranet.%[1]s",
      "httpRealm": "Staff only",
      "formSubmitURL": null,
      "usernameField": "",
      "passwordField": "",
      "encryptedUsername": "%[8]s",
      "encryptedPassword": "%[9]s",
      "encType": 1,
      "timeCreated": %[10]d,
      "timesUsed": 7
    }
  ],
  "potentiallyVulnerablePasswords": [],
  "dismissedBreachAlertsByLoginGUID": {},
  "version": 3
}`

const firefoxExtensionsJSON = `{
  "schemaVersion": 36,
  "addons": [
    {
      "id": "tab-organizer@tabs.example",
      "version": "2.4.1",
      "type": "extension",
      "defaultLocale": {
        "name": "Tab Organizer",
        "description": "Groups tabs by site, \"neatly\" & <fast>",
        "creator": "Tabs Example",
        "homepageURL": "https://tabs.example/"
      },
      "active": true,
      "userDisabled": false,
      "location": "app-profile"
    },
    {
      "id": "{4b5ac9d3-1f2e-4d6c-9a8b-7c6d5e4f3a2b}",
      "version": "0.9.0",
      "type": "extension",
      "defaultLocale": {"name": "Reader Mode", "description": "Distraction-free reading", "homepageURL": null},
      "active": false,
      "userDisabled": true,
      "location": "app-profile"
    },
    {
      "id": "formautofill@mozilla.org",
      "version": "1.0.1",
      "type": "extension",
      "defaultLocale": {"name": "Form Autofill", "description": "Autofill forms with saved profiles.", "homepageURL": null},
      "active": true,
      "location": "app-system-defaults"
    },
    {
      "id": "default-theme@mozilla.org",
      "version": "1.3",
      "type": "theme",
      "defaultLocale": {"name": "System theme — auto", "description": "Follow the operating system setting.", "homepageURL": null},
      "active": true,
      "location": "app-builtin"
    }
  ]
}`
