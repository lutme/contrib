// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package oss

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	sdk "github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
)

// Exercise the actual SDK uploader and cleanup path against loopback. Never
// allow a default endpoint or real credentials in this test.
func TestMultipartCommitAndAbort(t *testing.T) {
	const key = "reports/part +.bin"
	data := bytes.Repeat([]byte{'a'}, int(sdk.DefaultUploadPartSize))
	data = append(data, []byte("tail")...)
	for _, reject := range []bool{false, true} {
		t.Run(fmt.Sprintf("reject=%t", reject), func(t *testing.T) {
			var started, completed, aborted, parts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/assets/"+key || r.Header.Get("Authorization") == "" || r.Header.Get("X-Oss-Security-Token") != "local-token" {
					t.Error("unexpected target or missing SDK credentials")
					w.WriteHeader(403)
					return
				}
				q := r.URL.Query()
				w.Header().Set("Content-Type", "application/xml")
				switch {
				case r.Method == "POST" && q.Has("uploads"):
					started.Add(1)
					io.WriteString(w, "<InitiateMultipartUploadResult><Bucket>assets</Bucket><Key>"+key+"</Key><UploadId>local</UploadId></InitiateMultipartUploadResult>")
				case q.Get("uploadId") != "local":
					t.Error("wrong upload ID")
					w.WriteHeader(400)
				case r.Method == "PUT":
					part := q.Get("partNumber")
					if part != "1" && part != "2" {
						t.Error("invalid part", part)
						w.WriteHeader(400)
						return
					}
					want := data[:sdk.DefaultUploadPartSize]
					if part == "2" {
						want = data[sdk.DefaultUploadPartSize:]
					}
					b, err := io.ReadAll(r.Body)
					if err != nil || !bytes.Equal(b, want) {
						t.Errorf("part %s: got %d bytes: %v", part, len(b), err)
					}
					if reject && part == "2" {
						w.WriteHeader(403)
						io.WriteString(w, "<Error><Code>AccessDenied</Code><Message>test</Message></Error>")
						return
					}
					parts.Add(1)
					w.Header().Set("ETag", `"part-`+part+`"`)
					w.WriteHeader(200)
				case r.Method == "POST":
					b, err := io.ReadAll(r.Body)
					if err != nil || bytes.Index(b, []byte("part-1")) < 0 || bytes.Index(b, []byte("part-1")) >= bytes.Index(b, []byte("part-2")) {
						t.Error("invalid completion order")
					}
					completed.Add(1)
					io.WriteString(w, "<CompleteMultipartUploadResult><ETag>combined</ETag></CompleteMultipartUploadResult>")
				case r.Method == "DELETE":
					aborted.Add(1)
					w.WriteHeader(204)
				default:
					t.Error("unexpected SDK call")
					w.WriteHeader(400)
				}
			}))
			defer server.Close()
			c, err := (options{Endpoint: server.URL, PathStyle: true, Region: "cn-hangzhou", Bucket: "assets", Id: "fixture", Secret: "local-only", Token: "local-token"}).open(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer c.close()
			if !active.CompareAndSwap(nil, c) {
				t.Fatal("another active client")
			}
			defer active.CompareAndSwap(c, nil)
			err = Put(key, bytes.NewReader(data))
			if reject {
				var serviceErr *sdk.ServiceError
				if !errors.As(err, &serviceErr) || serviceErr.StatusCode != 403 || completed.Load() != 0 || aborted.Load() != 1 {
					t.Errorf("error=%T commit=%d abort=%d", err, completed.Load(), aborted.Load())
				}
			} else if err != nil || parts.Load() != 2 || completed.Load() != 1 || aborted.Load() != 0 {
				t.Errorf("error=%T parts=%d commit=%d abort=%d", err, parts.Load(), completed.Load(), aborted.Load())
			}
			if started.Load() != 1 {
				t.Fatal("unexpected initiation count", started.Load())
			}
		})
	}
}
