//go:build external_static

package main

import (
	"errors"
	"io/fs"
)

func getEmbeddedStatic() (fs.FS, error) {
	return nil, errors.New("este binario se compiló con -tags external_static; especifica -static-zip o -static-dir")
}
