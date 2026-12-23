package dbus

const (
	// nameBuckets of nameBucketLen names each are what a connection
	// remembers.
	nameBuckets   = 32
	nameBucketLen = 4
	// maxCachedName bounds the length of one, and with it what a peer can
	// have a connection keep.
	maxCachedName = 128
)

// nameCache holds the names a connection receives over and over: its
// peers, their objects, interfaces, members and properties, and the
// signatures of what they carry (lys-lib patch). Each is kept as the
// interface value a message holds, so that one met again allocates
// nothing. A new name takes the place of the oldest in its bucket, which a
// peer can bring about at will: it costs allocations and nothing else. A
// nil cache remembers nothing.
type nameCache struct {
	buckets [nameBuckets][nameBucketLen]any
}

// bucket is where the name spelled b is kept, nil when it is not to be.
// The hash is FNV-1a.
func (c *nameCache) bucket(b []byte) *[nameBucketLen]any {
	if c == nil || len(b) > maxCachedName {
		return nil
	}
	hash := uint32(2166136261)
	for _, char := range b {
		hash = (hash ^ uint32(char)) * 16777619
	}
	return &c.buckets[hash%nameBuckets]
}

// remember puts name first in the bucket, which drops its last.
func remember(bucket *[nameBucketLen]any, name any) any {
	if bucket != nil {
		copy(bucket[1:], bucket[:])
		bucket[0] = name
	}
	return name
}

// cachedName is the name spelled b as a T in an interface.
func cachedName[T string | ObjectPath](c *nameCache, b []byte) any {
	bucket := c.bucket(b)
	if bucket != nil {
		for _, kept := range bucket {
			if name, ok := kept.(T); ok && string(name) == string(b) {
				return kept
			}
		}
	}
	return remember(bucket, T(b))
}

// signature is the Signature spelled b, in an interface. It panics on one
// that is not valid, which is never kept.
func (c *nameCache) signature(b []byte) any {
	bucket := c.bucket(b)
	if bucket != nil {
		for _, kept := range bucket {
			if sig, ok := kept.(Signature); ok && sig.str == string(b) {
				return kept
			}
		}
	}
	sig, err := ParseSignature(string(b))
	if err != nil {
		panic(err)
	}
	return remember(bucket, sig)
}

// decodeName decodes the key of a dict, which is likely the name of a
// property.
func (dec *decoder) decodeName() string {
	return cachedName[string](dec.names, dec.stringBytes()).(string)
}
