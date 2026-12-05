package password

const (
	// OWASP minimum for Argon2id: 19 MiB, 2 iterations, 1 lane.
	memoryKiB   = 19456
	iterations  = 2
	parallelism = 1
	saltBytes   = 16
	keyBytes    = 32

	// Upper bounds on parsed hashes, so a planted hash cannot exhaust memory.
	maxMemoryKiB   = 256 << 10
	maxIterations  = 10
	maxParallelism = 4
	maxSaltBytes   = 64
	maxHashBytes   = 64
	minSaltBytes   = 8
	minHashBytes   = 16

	maxPasswordBytes = 1024
	maxConcurrent    = 8

	hashFormat = "$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s"
)
