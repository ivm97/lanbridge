//go:build !darwin

package tun

func normalizeName(name string) string {
	if name == "" {
		return "lanbridge0"
	}
	return name
}
