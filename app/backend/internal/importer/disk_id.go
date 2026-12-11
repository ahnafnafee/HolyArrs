package importer

// DiskID names the disk (filesystem) holding path, so folders on one disk
// can share what is counted against its free space; "" when unknown.
func DiskID(path string) string { return diskID(path) }
