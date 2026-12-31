package dictation

import "context"

// ownMemory is for the systems that map memory the Unix way; here Go's own does.
func ownMemory(ctx context.Context) context.Context { return ctx }
