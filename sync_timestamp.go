package identitysdk

import "time"

// SyncTimestamp returns the server's current Unix time in milliseconds for sync_at.
func SyncTimestamp() int64 {
	return time.Now().UnixMilli()
}
