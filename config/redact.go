package config

import (
	"errors"
	"net/url"
	"strings"
)

// Redacted replaces a hidden value. Its length is fixed, so it only reveals that a value is set.
const Redacted = "****"

var errMalformedUri = errors.New("malformed URI (details hidden, they may contain credentials)")

// basePrintableKeys lists the base variables that are printed as they are.
var basePrintableKeys = keySet(
	CfgPulseDeployment,
	CfgHostName,
	CfgLoglevel,
	CfgLogJsonFormat,
	CfgHttpReadTimeoutMs,
	CfgHttpWriteTimeoutMs,
	CfgWsKeepAliveSec,
	CfgWsReadBufferSizeBytes,
	CfgWsWriteBufferSizeBytes,
	CfgWsWriteCompress,
	CfgWsWriteTimeoutSec,
	CfgWsPongTimeoutSec,
	CfgTopicPartitions,
	CfgEnableGoRuntimeProfiler,
	CfgGoRuntimeProfilerAddr,
	CfgBigQueryUri, // bq://project:dataset holds no credentials and net/url cannot parse it
	CfgBigQueryBatchSize,
	CfgBigQueryBatchTimeoutSec,
	CfgEnableMessageOrdering,
	CfgPubSubNumOfGoroutines,
	CfgPubSubMaxOutstandingMessages,
	CfgPubSubMaxOutstandingBytes,
	CfgPubSubAckDeadline,
	CfgRdsInstanceName,
	CfgMaxDbConnections,
	CfgUnderTest,
)

// baseUriKeys lists the base variables that are printed after RedactUri.
var baseUriKeys = keySet(
	CfgDatabaseUri,
	CfgDatastoreUri,
	CfgMessagingUri,
	CfgDataCacheUri,
	CfgStreamingUri,
)

func keySet(keys ...string) map[string]struct{} {
	set := make(map[string]struct{}, len(keys))
	addKeys(set, keys)
	return set
}

func addKeys(set map[string]struct{}, keys []string) {
	for _, key := range keys {
		set[key] = struct{}{}
	}
}

func hasKey(set map[string]struct{}, key string) bool {
	_, ok := set[key]
	return ok
}

// AllowPrint marks variables that hold no secrets, so that DisplayValue returns them as they are.
// Safe for concurrent use when initialized via config.Get().
func (c *BaseConfig) AllowPrint(keys ...string) {
	c.lock()
	defer c.unlock()
	if c.printableKeys == nil {
		c.printableKeys = keySet()
	}
	addKeys(c.printableKeys, keys)
}

// AllowPrintUri marks variables that hold a URI, so that DisplayValue returns them without credentials.
// Do not use it for URIs whose path is a secret, such as webhook addresses.
// Safe for concurrent use when initialized via config.Get().
func (c *BaseConfig) AllowPrintUri(keys ...string) {
	c.lock()
	defer c.unlock()
	if c.uriKeys == nil {
		c.uriKeys = keySet()
	}
	addKeys(c.uriKeys, keys)
}

// DisplayValue returns the value of a variable in a form that is safe to print.
// A variable that is neither a known base variable nor marked with AllowPrint or
// AllowPrintUri is masked, so a new secret stays hidden even if nobody classifies it.
func (c *BaseConfig) DisplayValue(key string) string {
	c.rlock()
	value := c.cfg[key]
	isUri := hasKey(baseUriKeys, key) || hasKey(c.uriKeys, key)
	isPrintable := hasKey(basePrintableKeys, key) || hasKey(c.printableKeys, key)
	c.runlock()
	switch {
	case value == "":
		return ""
	case isUri:
		return RedactUri(value)
	case isPrintable:
		return value
	default:
		return Redacted
	}
}

// RedactUri returns uri in a form that is safe to log: the user info and the query are
// masked and the fragment is dropped. A value that is not a well-formed URI is masked entirely.
func RedactUri(uri string) string {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return ""
	}
	parsed, err := url.Parse(uri)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return Redacted
	}
	// An '@' after the host means that an unescaped '/', '?' or '#' in the password
	// ended the host part early, so the password is spread over the rest.
	if strings.Contains(parsed.Path+parsed.RawQuery+parsed.Fragment, "@") {
		return Redacted
	}

	var sb strings.Builder
	sb.WriteString(parsed.Scheme + "://")
	if parsed.User != nil {
		sb.WriteString(Redacted + "@")
	}
	sb.WriteString(parsed.Host + parsed.EscapedPath())
	if parsed.RawQuery != "" {
		sb.WriteString("?" + Redacted)
	}
	return sb.String()
}

// RedactUriError returns err in a form that is safe to log, where err is the result of
// connecting to uri. Parse errors quote the raw URI, password included, so for a
// malformed uri the error is replaced by a generic one.
func RedactUriError(uri string, err error) error {
	if err == nil {
		return nil
	}
	// Parse the untrimmed value, as the callers do: a trailing newline is enough to make
	// the parser fail and quote it.
	if _, parseErr := url.Parse(uri); parseErr != nil || RedactUri(uri) == Redacted {
		return errMalformedUri
	}
	return err
}
