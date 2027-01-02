// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package swagger

import (
	"mime/multipart"
	"reflect"
	"strings"
	"testing"

	"github.com/gblgo/gbl"
)

func TestBodyFieldDocumentationIsOperationLocal(t *testing.T) {
	type Order struct {
		Count int8 `json:"count"`
	}
	first := gbl.Route{Method: "POST", Path: "/one", ParamNames: []string{"order"}, Handler: func(order Order) {}, Doc: &gbl.RouteDoc{
		Params: map[string]string{"count": "Units purchased"}, Examples: map[string]string{"count": "12"},
	}}
	second := first
	second.Path, second.Doc = "/two", nil
	data, err := (options{Title: "test", Version: "1"}).document([]gbl.Route{first, second})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), "Units purchased") != 1 || !strings.Contains(string(data), `"example":12`) {
		t.Fatalf("missing typed operation example: %.400s", data)
	}
	if _, err := exampleValue(reflect.TypeFor[int8](), "128"); err == nil {
		t.Fatal("out-of-range example accepted")
	}
}

func TestMultipartDTO(t *testing.T) {
	type Form struct {
		File  *multipart.FileHeader
		Title string
	}
	type Attachment struct {
		Files []*multipart.FileHeader
	}
	type Nested struct {
		Title string
		Data  *Attachment
	}
	for _, handler := range []any{
		func(form Form) {},
		func(form Nested) {},
		func(form []multipart.FileHeader) {},
		func(form *multipart.FileHeader) {},
	} {
		data, err := (options{Title: "test", Version: "1"}).document([]gbl.Route{{Method: "POST", Path: "/upload", ParamNames: []string{"form"}, Handler: handler}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "multipart/form-data") || !strings.Contains(string(data), "binary") {
			t.Errorf("missing multipart declaration for %T: %s", handler, data)
		}
	}
}
