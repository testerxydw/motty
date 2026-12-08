package workbench

import (
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"

	"motty/internal/dbclient"
	"motty/internal/i18n"
)

// The badge controls offer a controlled preset set only: no arbitrary colours,
// images or brand logos. Unknown or empty values fall back to "auto".
var (
	databaseBadgeIconStyles = []string{"auto", "mysql", "redis", "database"}
	databaseBadgeColors     = []string{"auto", "accent", "success", "warning", "danger"}
)

func databaseBadgeIconStyleChoice(value string) string {
	if slices.Contains(databaseBadgeIconStyles, value) {
		return value
	}
	return "auto"
}

func databaseBadgeColorChoice(value string) string {
	if slices.Contains(databaseBadgeColors, value) {
		return value
	}
	return "auto"
}

type databaseProfileDraft struct {
	ProfileID       string
	Editing         bool
	Capability      databaseCapability
	Profile         databaseProfile
	Host            string
	Port            uint16
	Password        string
	PasswordTouched bool
	RemovePassword  bool
	OpenAfterSave   bool
	Revision        uint64
}

func databaseDefaultDraft(kind dbclient.Kind) databaseProfileDraft {
	capability := databaseCapabilityFor(kind)
	return databaseProfileDraft{
		Capability: capability,
		Host:       "127.0.0.1",
		Port:       capability.DefaultPort,
	}
}

func databaseAddressFor(host string, port uint16) string {
	return net.JoinHostPort(host, strconv.FormatUint(uint64(port), 10))
}

func databaseSplitAddress(address string) (string, uint16, bool) {
	value := strings.TrimSpace(address)
	if value == "" {
		return "", 0, false
	}
	host, portText, err := net.SplitHostPort(value)
	if err != nil {
		return "", 0, false
	}
	number, err := strconv.ParseUint(portText, 10, 16)
	if err != nil || number == 0 {
		return "", 0, false
	}
	return strings.Trim(host, "[]"), uint16(number), true
}

func validDatabaseHost(host string) bool {
	if host == "" || len(host) > 253 || strings.ContainsAny(host, " \t\r\n/\\@") {
		return false
	}
	if strings.Contains(host, ":") {
		address := net.ParseIP(strings.Trim(host, "[]"))
		return address != nil
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, char := range label {
			if char != '-' && (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') && (char < '0' || char > '9') {
				return false
			}
		}
	}
	return true
}

func validDatabaseAddress(address string) bool {
	host, port, ok := databaseSplitAddress(address)
	return ok && validDatabaseHost(host) && port != 0
}

func normalizeDatabaseDraft(draft *databaseProfileDraft, m i18n.DatabaseMessages) string {
	if draft == nil {
		return m.ErrorKindPlanned
	}
	if !draft.Capability.Available {
		return fmt.Sprintf(m.ErrorKindPlanned, strings.ToUpper(string(draft.Capability.Kind)))
	}
	host := strings.TrimSpace(draft.Host)
	port := draft.Port
	// A draft that carries only the derived address — a legacy bookmark, or a
	// caller that assembled the profile itself — is split here exactly like the
	// store's half-migrated entries, so every bookmark leaves normalization with
	// the same host/port truth beside its address.
	if host == "" && port == 0 {
		if parsedHost, parsedPort, ok := databaseSplitAddress(draft.Profile.Address); ok {
			host, port = parsedHost, parsedPort
		}
	}
	if parsedHost, parsedPort, ok := databaseSplitAddress(host); ok {
		host, port = parsedHost, parsedPort
	}
	host = strings.Trim(host, "[]")
	if port == 0 {
		port = draft.Capability.DefaultPort
	}
	if !validDatabaseHost(host) {
		return m.ErrorHost
	}
	if port == 0 {
		return m.ErrorPort
	}
	profile := draft.Profile
	// The identity of the bookmark travels in ProfileID; an edit must keep it so
	// the save replaces that bookmark instead of appending a look-alike.
	if profile.ID == "" {
		profile.ID = draft.ProfileID
	}
	if len(profile.Username) > 255 || len(draft.Password) > 4096 {
		return m.ErrorLogin
	}
	if len(profile.Database) > 255 || len(profile.ServerName) > 253 {
		return m.ErrorDatabase
	}
	// The capability carries the kind a new bookmark is being created as; the
	// profile's own Kind is only assigned below, so reading it here would skip
	// the Redis index check for every draft the dialog builds.
	if draft.Capability.Kind == dbclient.Redis && profile.Database != "" {
		number, err := strconv.Atoi(profile.Database)
		if err != nil || number < 0 {
			return m.ErrorRedisDatabase
		}
	}
	profile.Kind = draft.Capability.Kind
	profile.Host = host
	profile.Port = port
	profile.Address = databaseAddressFor(host, port)
	if profile.HostID != "" {
		profile.JumpHostID = profile.HostID
	}
	draft.Host, draft.Port, draft.Profile = host, port, profile
	return ""
}
