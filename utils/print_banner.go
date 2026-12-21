package utils

import (
	"fmt"

	"github.com/go-yaaf/yaaf-common/config"
)

// PrintBanner displays the application's banner and lists the non-empty configuration variables in alphabetical order.
// Values are printed only if they are known to be safe: credentials in URIs are masked, and so is every variable that
// was not marked with config.BaseConfig AllowPrint or AllowPrintUri (see config.BaseConfig DisplayValue).
func PrintBanner(banner string) {
	fmt.Print(banner)
	cfg := config.Get()
	for _, key := range cfg.GetAllKeysSorted() {
		if value := cfg.DisplayValue(key); value != "" {
			fmt.Printf("%s: %s\n", key, value)
		}
	}
}
