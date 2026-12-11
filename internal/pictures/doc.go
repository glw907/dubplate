// Package pictures keeps the library's album covers: it checks and
// re-encodes every image under fixed limits, stores each as a
// content-addressed JPEG under the state directory, serves the stored
// files to members, and fills each accepted album's cover from its own
// uploaded files.
//
// The package owns the pictures and covers tables. Every byte it
// stores came from its own encoder, whatever the image's origin.
package pictures
