// The recover utility helps to work with `recover` in bit pleasant way.

package utils

import "errors"

// RecoverAll performs recover for all panics.
//
// Sample usage:
//
//	defer RecoverAll(func(err any) {
//		fmt.Printf("got error: %s", err)
//	})
func RecoverAll(cb func(v any)) {
	r := recover()
	if cb != nil {
		cb(r)
	}
}

// RecoverOne calls the callback function: cb with recovered value
// in case when recovered value equals to e otherwise panic won't be recovered and will be propagated.
//
// Sample usage:
//
//	defer recover.One(ErrorUsernameBlank, func(err any) {
//		fmt.Printf("got error: %s", err)
//	})
func RecoverOne(e error, cb func(v any)) {
	r := recover()
	if r == nil {
		return
	}

	if inErrors(r, []error{e}) {
		if cb != nil {
			cb(r)
		}
		return
	}
	panic(r)
}

// RecoverAny calls the callback function: cb with recovered value
// in case when recovered value exists in slice errors.
//
// Sample usage:
//
//			defer recover.Any([]error{ErrorUsernameBlank, ErrorUsernameAlreadyTaken}, func(err any) {
//	 		fmt.Printf("got error: %s", err)
//			})
func RecoverAny(errs []error, cb func(v any)) {
	r := recover()
	if r == nil {
		return
	}

	if len(errs) == 0 || inErrors(r, errs) {
		if cb != nil {
			cb(r)
		}
		return
	}
	panic(r)
}

// inErrors checks if the given error is included in the error list.
func inErrors(e any, errs []error) bool {
	rErr, isErr := e.(error)
	for _, err := range errs {
		if e == err || (isErr && errors.Is(rErr, err)) {
			return true
		}
	}
	return false
}
