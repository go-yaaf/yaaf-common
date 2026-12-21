package test

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/go-yaaf/yaaf-common/config"
)

func TestPrintBannerPrintsVariablesMarkedByTheApplication(t *testing.T) {
	setVar(t, "BANNER_TEST_CRON", "0 3 * * *")
	setVar(t, "BANNER_TEST_SERVICE_URL", "http://user:pw@service:8080/v1")
	config.Get().AllowPrint("BANNER_TEST_CRON")
	config.Get().AllowPrintUri("BANNER_TEST_SERVICE_URL")
	out := bannerOutput(t)
	requireLine(t, out, "BANNER_TEST_CRON: 0 3 * * *")
	requireLine(t, out, "BANNER_TEST_SERVICE_URL: http://****@service:8080/v1")
}

// Marking a URI variable as printable must not expose its credentials.
func TestDisplayValueUriWinsOverPrintable(t *testing.T) {
	setVar(t, config.CfgDatastoreUri, "https://user:pw@es:9243")
	config.Get().AllowPrint(config.CfgDatastoreUri)
	if got := config.Get().DisplayValue(config.CfgDatastoreUri); got != "https://****@es:9243" {
		t.Errorf("got %q", got)
	}
}

// Every base variable must be classified; otherwise it is masked and the banner is of no use.
func TestEveryBaseVariableIsClassified(t *testing.T) {
	for _, key := range config.Get().GetAllKeysSorted() {
		if strings.HasPrefix(key, "BANNER_TEST_") {
			continue
		}
		setVar(t, key, "https://host")
		if config.Get().DisplayValue(key) == config.Redacted {
			t.Errorf("%s is not classified in config/redact.go", key)
		}
	}
}

func TestRedactUri(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"no credentials", "http://service:8080/v1", "http://service:8080/v1"},
		{"user and password", "postgres://user:pw@db:5432/main", "postgres://****@db:5432/main"},
		{"password only", "redis://:pw@cache:6379/0", "redis://****@cache:6379/0"},
		{"token as user name", "redis://pw@cache:6379", "redis://****@cache:6379"},
		{"query", "postgres://db/main?password=pw", "postgres://db/main?****"},
		{"fragment", "https://host/a#pw", "https://host/a"},
		{"surrounding spaces", " https://host/a ", "https://host/a"},
		{"unescaped percent", "postgres://user:p%w@db:5432/main", "****"},
		{"unescaped slash", "postgres://user:12/pw@db:5432/main", "****"},
		{"unescaped question mark", "postgres://user:12?pw@db:5432/main", "****"},
		{"unescaped hash", "postgres://user:12#pw@db:5432/main", "****"},
		{"not a uri", "pw", "****"},
		{"opaque", "mailto:pw", "****"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := config.RedactUri(tt.in); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Parse errors quote the raw URI, so they must be replaced; other errors are kept for diagnosis.
func TestRedactUriError(t *testing.T) {
	for _, bad := range []string{"redis://:p%w@cache:6379", "redis://:pw@cache:6379\n", "redis://:pw@cache:6379 "} {
		_, parseErr := url.Parse(bad)
		if parseErr == nil {
			t.Fatalf("%q must not be parsable", bad)
		}
		if got := config.RedactUriError(bad, parseErr).Error(); strings.Contains(got, "w@") {
			t.Errorf("password exposed: %s", got)
		}
	}
	refused := errors.New("connection refused")
	if got := config.RedactUriError("redis://:pw@cache:6379", refused); got != refused {
		t.Errorf("got %v", got)
	}
	if got := config.RedactUriError("redis://:p%w@cache", nil); got != nil {
		t.Errorf("got %v", got)
	}
}

// Applications embed a copy of the singleton (BaseConfig: *config.Get()). Variables marked
// on the copy must be visible to PrintBanner, as variables added on the copy are.
func TestPrintBannerSeesVariablesMarkedOnACopy(t *testing.T) {
	setVar(t, "BANNER_TEST_COPY", "5")
	setVar(t, "BANNER_TEST_COPY_URL", "http://user:pw@service:8080")
	appConfig := struct{ config.BaseConfig }{BaseConfig: *config.Get()}
	appConfig.AllowPrint("BANNER_TEST_COPY")
	appConfig.AllowPrintUri("BANNER_TEST_COPY_URL")
	out := bannerOutput(t)
	requireLine(t, out, "BANNER_TEST_COPY: 5")
	requireLine(t, out, "BANNER_TEST_COPY_URL: http://****@service:8080")
}
