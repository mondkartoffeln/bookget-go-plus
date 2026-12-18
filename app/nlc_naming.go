package app

import (
	"errors"
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	nlcInputTagPattern = regexp.MustCompile(`(?is)<input\b[^>]*>`)
	nlcAttrPattern     = regexp.MustCompile(`(?is)([a-zA-Z_:][a-zA-Z0-9_:.-]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	nlcJSTitlePattern  = regexp.MustCompile(`(?is)\bvar\s+title\s*=\s*(?:'([^']*)'|"([^"]*)")`)
	nlcTitleDivPattern = regexp.MustCompile(`(?is)<div[^>]*class\s*=\s*["'][^"']*\btitle\b[^"']*["'][^>]*>\s*([^<]+?)\s*</div>`)
)

func nlcAttrValue(tag, wanted string) string {
	for _, match := range nlcAttrPattern.FindAllStringSubmatch(tag, -1) {
		if !strings.EqualFold(match[1], wanted) {
			continue
		}
		for _, value := range match[2:] {
			if value != "" {
				return html.UnescapeString(value)
			}
		}
	}
	return ""
}

func cleanNLCTitle(value string) string {
	value = html.UnescapeString(value)
	return strings.Join(strings.Fields(value), " ")
}

// extractNlcTitle reads the human-readable title from a NLC reader/search
// page. It replaces the old fallback of naming a whole set by its numeric FID.
func extractNlcTitle(body []byte) string {
	text := string(body)
	for _, tag := range nlcInputTagPattern.FindAllString(text, -1) {
		if strings.EqualFold(nlcAttrValue(tag, "id"), "title") || strings.EqualFold(nlcAttrValue(tag, "name"), "title") {
			if value := cleanNLCTitle(nlcAttrValue(tag, "value")); value != "" {
				return value
			}
		}
	}
	if match := nlcJSTitlePattern.FindStringSubmatch(text); match != nil {
		for _, value := range match[1:] {
			if value = cleanNLCTitle(value); value != "" {
				return value
			}
		}
	}
	if match := nlcTitleDivPattern.FindStringSubmatch(text); match != nil {
		return cleanNLCTitle(match[1])
	}
	return ""
}

// extractNlcOpenBookURLs returns the ordered volume links from a search detail
// page. Keeping this separate from getVolumes lets the same parser be reused
// when a single-volume reader URL needs its ordinal in the parent set.
func extractNlcOpenBookURLs(text string, base *url.URL) []string {
	aUrls := regexp.MustCompile(`(?is)<a\b[^>]*class="a1"[^>]*href="([^"]+)OutOpenBook/([^"]+)"`).FindAllStringSubmatch(text, -1)
	volumes := make([]string, 0, len(aUrls))
	for _, uri := range aUrls {
		pageURL := fmt.Sprintf("%s://%s%sOutOpenBook/%s", base.Scheme, base.Host, uri[1], uri[2])
		volumes = append(volumes, html.UnescapeString(pageURL))
	}
	return volumes
}

func nlcVolumeBase(name string, ordinal int) string {
	return fmt.Sprintf("%s.卷%03d", name, ordinal)
}

// migrateLegacyNlcFolder upgrades the numeric output from v0.1.x without
// downloading the books again:
//
//	411999013732/411999013732_0001.pdf  ->  墨子/墨子.卷001.pdf
//
// It only acts on the numeric FID folder. A user-chosen custom folder is left
// untouched, and an already-populated title folder is never overwritten.
func migrateLegacyNlcFolder(root, bookID, folderName string, volumeCount int) error {
	if root == "" || bookID == "" || folderName == "" || bookID == folderName || volumeCount < 1 {
		return nil
	}
	oldDir := filepath.Join(root, bookID)
	newDir := filepath.Join(root, folderName)
	oldInfo, err := os.Stat(oldDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !oldInfo.IsDir() {
		return nil
	}

	moved := false
	if newInfo, statErr := os.Stat(newDir); errors.Is(statErr, os.ErrNotExist) {
		if err := os.Rename(oldDir, newDir); err != nil {
			return err
		}
		moved = true
	} else if statErr == nil && newInfo.IsDir() {
		// ResolveFolder has just created the new title folder. If it is still
		// empty, move the old tree over it to preserve the original PDFs.
		if entries, readErr := os.ReadDir(newDir); readErr == nil && len(entries) == 0 {
			if removeErr := os.Remove(newDir); removeErr == nil {
				if err := os.Rename(oldDir, newDir); err == nil {
					moved = true
				} else {
					_ = os.MkdirAll(newDir, 0755)
					return err
				}
			}
		}
	}

	// The fresh v0.1.x naming was FID_NNNN.pdf even after an automatic rename.
	// Rename those files too, but only after the whole old tree moved.
	if moved {
		for i := 1; i <= volumeCount; i++ {
			oldFile := filepath.Join(newDir, fmt.Sprintf("%s_%04d.pdf", bookID, i))
			newFile := filepath.Join(newDir, nlcVolumeBase(folderName, i)+".pdf")
			if _, err := os.Stat(oldFile); err != nil {
				continue
			}
			if _, err := os.Stat(newFile); err == nil {
				continue
			}
			if err := os.Rename(oldFile, newFile); err != nil {
				return err
			}
		}
	}
	return nil
}
