// Package safari is the Safari base: default and named profiles under ~/Library, their files, and the login keychain.
package safari

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/snapshot"
	"github.com/moond4rk/hackbrowserdata/internal/sqlitex"
)

// Paths below are relative to the user data dir, ~/Library.
const (
	defaultProfileDir = "Safari"
	containerDir      = "Containers/com.apple.Safari/Data/Library"
	namedProfilesDir  = containerDir + "/Safari/Profiles"

	defaultProfileName = "default"
)

// Profiles are SafariTabs.db bookmarks rows with subtype=2; "DefaultProfile" is the default, which has no UUID dir.
const (
	tabsDatabasePath       = containerDir + "/Safari/SafariTabs.db"
	profileSubtype         = 2
	defaultProfileSentinel = "DefaultProfile"
)

// unsafeNameChars are path-unsafe bytes for filenames and CSV values; Unicode letters (CJK etc.) survive.
var unsafeNameChars = regexp.MustCompile(`[/\\:*?"<>|\x00-\x1f]+`)

// uuidPattern only checks the canonical 8-4-4-4-12 hex form; it does not parse the UUID.
var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

// FindProfiles returns dir with its profiles, those that hold data, the default one first. Without a Safari it returns
// fs.ErrNotExist.
func FindProfiles(ctx context.Context, dir browser.UserDataDir) (browser.UserDataDir, error) {
	return findProfiles(ctx, dir, defaultProfileDir)
}

// FindUserDataDir takes the path of a Safari directory, whose parent stands in for ~/Library.
func FindUserDataDir(ctx context.Context, safariBrowser browser.Browser, path string) (browser.UserDataDir, error) {
	dir := browser.UserDataDir{ID: safariBrowser.UserDataDirID(0), Browser: safariBrowser, Path: filepath.Dir(path)}
	return findProfiles(ctx, dir, filepath.Base(path))
}

// findProfiles takes the named profiles from SafariTabs.db, which alone knows their names. When it cannot be read,
// their directories stand in for it, and ProfilesErr says why; a missing database is no failure.
func findProfiles(ctx context.Context, dir browser.UserDataDir, defaultDir string) (browser.UserDataDir, error) {
	if _, err := os.Stat(filepath.Join(dir.Path, defaultDir)); err != nil {
		return browser.UserDataDir{}, err
	}
	named, databaseErr := readNamedProfilesFromDB(ctx, dir.Path)
	if databaseErr != nil {
		var dirErr error
		named, dirErr = readNamedProfilesFromDir(dir.Path)
		dir.ProfilesErr = errors.Join(ignoreNotExist(databaseErr), ignoreNotExist(dirErr))
	}
	dir.Profiles = append([]browser.Profile{{Name: defaultProfileName, RelativePath: defaultDir}}, named...)
	disambiguateNames(dir.Profiles)

	var withData []browser.Profile
	for _, profile := range dir.Profiles {
		if browser.HasData(dir.Path, profile, FileSpecs(dir, profile)) {
			withData = append(withData, profile)
		}
	}
	dir.Profiles = withData
	return dir, nil
}

func ignoreNotExist(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// readNamedProfilesFromDB reads a copy, never Safari's live file.
func readNamedProfilesFromDB(ctx context.Context, library string) ([]browser.Profile, error) {
	captured, err := snapshot.Capture(ctx, library, []string{tabsDatabasePath})
	if err != nil {
		return nil, fmt.Errorf("SafariTabs.db: %w", err)
	}
	defer captured.Close()
	path, err := captured.Lookup(tabsDatabasePath)
	if err != nil {
		return nil, fmt.Errorf("SafariTabs.db: %w", err)
	}

	database, err := sqlitex.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open SafariTabs.db: %w", err)
	}
	defer database.Close()

	rows, err := database.QueryContext(ctx,
		`SELECT external_uuid, server_id, title FROM bookmarks WHERE subtype = ? AND external_uuid != ?`,
		profileSubtype, defaultProfileSentinel,
	)
	if err != nil {
		return nil, fmt.Errorf("query SafariTabs.db: %w", err)
	}
	defer rows.Close()

	var out []browser.Profile
	for rows.Next() {
		var externalUUID, serverID, title sql.NullString
		if err := rows.Scan(&externalUUID, &serverID, &title); err != nil {
			return nil, fmt.Errorf("read SafariTabs.db: %w", err)
		}
		if !isCanonicalUUID(externalUUID.String) {
			continue
		}
		profile := newNamedProfile(externalUUID.String, title.String)
		// Safari 27 names the dir that holds a profile's history for server_id, not for external_uuid.
		if isCanonicalUUID(serverID.String) && hasHistory(library, namedProfilesDir+"/"+serverID.String) {
			profile.RelativePath = namedProfilesDir + "/" + serverID.String
		}
		out = append(out, profile)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate SafariTabs.db rows: %w", err)
	}
	return out, nil
}

// readNamedProfilesFromDir makes each name from the UUID, as only SafariTabs.db knows the real one.
func readNamedProfilesFromDir(library string) ([]browser.Profile, error) {
	entries, err := os.ReadDir(filepath.Join(library, filepath.FromSlash(namedProfilesDir)))
	if err != nil {
		return nil, err
	}

	var out []browser.Profile
	for _, entry := range entries {
		if !entry.IsDir() || !isCanonicalUUID(entry.Name()) {
			continue
		}
		out = append(out, newNamedProfile(entry.Name(), ""))
	}
	return out, nil
}

func newNamedProfile(upperUUID, title string) browser.Profile {
	return browser.Profile{
		Name: resolveProfileName(title, upperUUID), RelativePath: namedProfilesDir + "/" + upperUUID, UUID: upperUUID,
	}
}

// hasHistory counts a History.db that cannot be checked, so the run reports it instead of leaving it out.
func hasHistory(library, relativePath string) bool {
	_, err := os.Stat(filepath.Join(library, filepath.FromSlash(relativePath), "History.db"))
	return !errors.Is(err, fs.ErrNotExist)
}

func isCanonicalUUID(value string) bool { return uuidPattern.MatchString(value) }

func resolveProfileName(title, upperUUID string) string {
	if name := sanitizeProfileName(title); name != "" {
		return name
	}
	return "profile-" + strings.ToLower(upperUUID[:8])
}

func sanitizeProfileName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	return unsafeNameChars.ReplaceAllString(name, "_")
}

func disambiguateNames(profiles []browser.Profile) {
	occurrences := make(map[string]int, len(profiles))
	for i := range profiles {
		original := profiles[i].Name
		if prior := occurrences[original]; prior > 0 {
			profiles[i].Name = fmt.Sprintf("%s-%d", original, prior+1)
		}
		occurrences[original]++
	}
}
