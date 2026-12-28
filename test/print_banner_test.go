package test

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/go-yaaf/yaaf-common/config"
	"github.com/go-yaaf/yaaf-common/utils"
)

// bannerOutput returns what PrintBanner writes to the standard output.
func bannerOutput(t *testing.T) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = stdout }()
	utils.PrintBanner("banner\n")
	_ = w.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// setVar registers a variable for one test; an empty variable is not printed.
func setVar(t *testing.T, key, value string) {
	t.Helper()
	old := config.Get().GetAllVars()[key]
	config.Get().AddConfigVar(key, value)
	t.Cleanup(func() { config.Get().AddConfigVar(key, old) })
}

func requireLine(t *testing.T, out, line string) {
	t.Helper()
	if !strings.Contains("\n"+out, "\n"+line+"\n") {
		t.Errorf("line %q not found in:\n%s", line, out)
	}
}

// A variable that nobody classified must be masked completely, whatever its format.
func TestPrintBannerMasksUnclassifiedVariables(t *testing.T) {
	values := map[string]string{
		"BANNER_TEST_HEX_KEY":  strings.Repeat("0123456789abcdef", 4),
		"BANNER_TEST_PASSWORD": "zQ-Xy_9 not hex",
		"BANNER_TEST_WEBHOOK":  "https://hooks.example.com/T0/secret",
		"BANNER_TEST_HARMLESS": "5",
	}
	for key, value := range values {
		setVar(t, key, value)
	}
	out := bannerOutput(t)
	for key := range values {
		requireLine(t, out, key+": ****")
	}
}

func TestPrintBannerRedactsUris(t *testing.T) {
	setVar(t, config.CfgDatabaseUri, "postgres://admin:pw@db:5432/main?password=pw")
	setVar(t, config.CfgDataCacheUri, "redis://token-as-user@cache:6379")
	out := bannerOutput(t)
	requireLine(t, out, config.CfgDatabaseUri+": postgres://****@db:5432/main?****")
	requireLine(t, out, config.CfgDataCacheUri+": redis://****@cache:6379")
}

func TestPrintBannerPrintsSafeVariablesSorted(t *testing.T) {
	setVar(t, config.CfgLoglevel, "DEBUG")
	setVar(t, config.CfgMaxDbConnections, "7")
	setVar(t, config.CfgBigQueryUri, "bq://project:dataset")
	out := bannerOutput(t)
	if !strings.HasPrefix(out, "banner\n") {
		t.Errorf("banner is missing:\n%s", out)
	}
	requireLine(t, out, config.CfgLoglevel+": DEBUG")
	requireLine(t, out, config.CfgBigQueryUri+": bq://project:dataset")
	if strings.Index(out, config.CfgLoglevel+":") > strings.Index(out, config.CfgMaxDbConnections+":") {
		t.Errorf("variables are not sorted:\n%s", out)
	}
}
