package app

const (
	fnvOffset64 = 14695981039346656037
	fnvPrime64  = 1099511628211
)

func hashAddString(h uint64, v string) uint64 {
	for i := range len(v) {
		h ^= uint64(v[i])
		h *= fnvPrime64
	}
	h ^= 0xff
	h *= fnvPrime64
	return h
}

func hashAddInt(h uint64, v int) uint64 {
	h ^= uint64(v)
	h *= fnvPrime64
	return h
}
