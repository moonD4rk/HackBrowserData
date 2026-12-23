//go:build !linux

package masterkey

// CloseKWallet has nothing to close: KWallet is a Linux store.
func CloseKWallet() {}
