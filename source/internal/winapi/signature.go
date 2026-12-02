package winapi

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var crypt32 = windows.NewLazySystemDLL("crypt32.dll")

var (
	cryptMsgGetParam = crypt32.NewProc("CryptMsgGetParam")
	cryptMsgClose    = crypt32.NewProc("CryptMsgClose")
)

const (
	cmsgSignerCertInfoParam = 7
	// Everything and the ES command line are published by voidtools only, so
	// a signature that verifies under another name is not the file we expect.
	everythingSigner = "voidtools PTY LTD"
)

// VerifiedSigner reports the subject common name of a program's Authenticode
// signature after Windows has validated the certificate chain. A file with no
// valid signature is an error.
func VerifiedSigner(path string) (string, error) {
	if err := verifyTrust(path); err != nil {
		return "", err
	}
	return signerName(path)
}

func verifyTrust(path string) error {
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	info := windows.WinTrustFileInfo{Size: uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})), FilePath: file}
	data := windows.WinTrustData{
		Size:                            uint32(unsafe.Sizeof(windows.WinTrustData{})),
		UIChoice:                        windows.WTD_UI_NONE,
		RevocationChecks:                windows.WTD_REVOKE_NONE,
		UnionChoice:                     windows.WTD_CHOICE_FILE,
		FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&info),
		StateAction:                     windows.WTD_STATEACTION_VERIFY,
	}
	verifyErr := windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data)
	data.StateAction = windows.WTD_STATEACTION_CLOSE
	_ = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data)
	if verifyErr != nil {
		return fmt.Errorf("签名无效：%w", verifyErr)
	}
	return nil
}

// signerName reads the certificate that signed the file's embedded PKCS#7
// structure and returns its simple display name.
func signerName(path string) (string, error) {
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	var (
		encoding, contentType, formatType uint32
		store, message                    windows.Handle
		context                           unsafe.Pointer
	)
	err = windows.CryptQueryObject(
		windows.CERT_QUERY_OBJECT_FILE,
		unsafe.Pointer(file),
		windows.CERT_QUERY_CONTENT_FLAG_PKCS7_SIGNED_EMBED,
		windows.CERT_QUERY_FORMAT_FLAG_BINARY,
		0,
		&encoding, &contentType, &formatType,
		&store, &message, &context,
	)
	if err != nil {
		return "", fmt.Errorf("无法读取签名证书：%w", err)
	}
	defer windows.CertCloseStore(store, 0)
	defer cryptMsgClose.Call(uintptr(message))

	var size uint32
	if r, _, callErr := cryptMsgGetParam.Call(uintptr(message), cmsgSignerCertInfoParam, 0, 0, uintptr(unsafe.Pointer(&size))); r == 0 {
		return "", fmt.Errorf("无法读取签名者信息：%w", callErr)
	}
	if size == 0 {
		return "", fmt.Errorf("签名中没有证书信息")
	}
	buf := make([]byte, size)
	if r, _, callErr := cryptMsgGetParam.Call(uintptr(message), cmsgSignerCertInfoParam, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))); r == 0 {
		return "", fmt.Errorf("无法读取签名者信息：%w", callErr)
	}
	cert, err := windows.CertFindCertificateInStore(store, encoding, 0, windows.CERT_FIND_SUBJECT_CERT, unsafe.Pointer(&buf[0]), nil)
	if err != nil {
		return "", fmt.Errorf("无法定位签名证书：%w", err)
	}
	defer windows.CertFreeCertificateContext(cert)
	name := make([]uint16, 256)
	if n := windows.CertGetNameString(cert, windows.CERT_NAME_SIMPLE_DISPLAY_TYPE, 0, nil, &name[0], uint32(len(name))); n == 0 {
		return "", fmt.Errorf("签名证书没有名称")
	}
	return windows.UTF16ToString(name), nil
}
