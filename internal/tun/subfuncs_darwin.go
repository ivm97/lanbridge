//go:build darwin

package tun

func normalizeName(name string) string {
	name = "utun"
	return name
}
