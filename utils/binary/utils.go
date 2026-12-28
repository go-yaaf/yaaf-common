package binary

import "unsafe"

func getStringFromBytes(bs []byte) string {
	return unsafe.String(unsafe.SliceData(bs), len(bs))
}

func expandSlice(bs *[]byte, sz int) {
	if *bs != nil && cap(*bs) >= sz {
		*bs = (*bs)[:sz]
		return
	}

	*bs = make([]byte, sz)
}
