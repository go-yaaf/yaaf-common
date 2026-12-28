package utils

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"sync"
)

// region Singleton pattern --------------------------------------------------------------------------------------------

// HashUtilsStruct is a struct that provides hashing utility functions.
// It is used as a singleton to offer a centralized and efficient way to perform hashing operations.
type HashUtilsStruct struct{}

var (
	doOnceForHashUtils sync.Once
	hashUtilsSingleton *HashUtilsStruct
)

// HashUtils returns a singleton instance of HashUtilsStruct.
// This factory method ensures that the HashUtilsStruct is instantiated only once,
// providing a single point of access to the hashing utilities.
func HashUtils() *HashUtilsStruct {
	doOnceForHashUtils.Do(func() {
		hashUtilsSingleton = &HashUtilsStruct{}
	})
	return hashUtilsSingleton
}

// endregion

// region Hash functions -----------------------------------------------------------------------------------------------

// Hash computes a 32-bit FNV-1a hash of a given string without heap allocations.
// FNV (Fowler-Noll-Vo) is a non-cryptographic hash function known for its speed and low collision rate.
//
// Parameters:
//
//	s: The input string to hash.
//
// Returns:
//
//	A uint32 representing the FNV-1a hash of the string.
func (t *HashUtilsStruct) Hash(s string) uint32 {
	const (
		offset32 uint32 = 2166136261
		prime32  uint32 = 16777619
	)
	h := offset32
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= prime32
	}
	return h
}

// HashStringToString computes the SHA-1 hash of a string and returns it as a base64-encoded string.
// SHA-1 is a cryptographic hash function, though it is no longer considered secure for cryptographic purposes.
// It is still suitable for non-security-related applications like generating unique identifiers.
//
// Deprecated: Use HashSHA256 for cryptographic hashing; SHA-1 is cryptographically weak.
//
// Parameters:
//
//	s: The input string to hash.
//
// Returns:
//
//	A string containing the raw, standard base64-encoded SHA-1 hash.
func (t *HashUtilsStruct) HashStringToString(s string) string {
	h := sha1.New()
	_, _ = h.Write([]byte(s))
	return base64.RawStdEncoding.EncodeToString(h.Sum(nil))
}

// HashSHA256 computes the SHA-256 hash of a string and returns it as a raw, standard base64-encoded string.
func (t *HashUtilsStruct) HashSHA256(s string) string {
	sum := sha256.Sum256([]byte(s))
	return base64.RawStdEncoding.EncodeToString(sum[:])
}

// endregion
