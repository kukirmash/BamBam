package media

import (
	"net/url"
	"slices"
	"strings"
)

// ------------------------------------------------------------------------------
// ValidGallery проверяет адреса фотографий и принадлежность обложки галерее.
func ValidGallery(photos []string, cover *string) bool {
	for _, photo := range photos {
		u, err := url.Parse(photo)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || strings.ContainsAny(photo, " \t\r\n") {
			return false
		}
	}
	if cover != nil && !slices.Contains(photos, *cover) {
		return false
	}
	return true
}
