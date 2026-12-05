package signature

import "time"

const (
	HeaderKeyID     = "X-Key-Id"
	HeaderTimestamp = "X-Timestamp"
	HeaderNonce     = "X-Nonce"
	HeaderSignature = "X-Signature"

	canonicalVersion = "v1"

	defaultMaxSkew   = 5 * time.Minute
	defaultBodyLimit = 1 << 20

	minSecretBytes = 32
	minNonceLength = 16
	maxNonceLength = 64
	maxKeyIDLength = 64
)
