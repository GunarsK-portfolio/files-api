package handlers

import (
	"fmt"
	"slices"
	"strings"
)

// fileTypes are the upload categories; every one holds images, all in the configured bucket
var fileTypes = []string{"portfolio-image", "miniature-image"}

var fileTypeList = strings.Join(fileTypes, ", ")

// checkFileType rejects a fileType outside fileTypes
func checkFileType(fileType string) error {
	if !slices.Contains(fileTypes, fileType) {
		return fmt.Errorf("invalid fileType: must be one of %s", fileTypeList)
	}
	return nil
}
