package everything

import "github.com/tiramission/winbox/source/internal/winapi"

// everythingSigner is the certificate subject every official voidtools program
// carries. A download that verifies under another name is rejected.
const everythingSigner = "voidtools PTY LTD"

func windowsSigner(path string) (string, error) {
	return winapi.VerifiedSigner(path)
}

func fileVersion(path string) string {
	return winapi.FileVersion(path)
}
