// Package fsys holds the file system reads the server makes of a
// directory: the space free on its file system, whether it is a mount
// point, and the name of a file's owner. The first two are built for
// Linux; elsewhere they refuse with [errors.ErrUnsupported].
package fsys
