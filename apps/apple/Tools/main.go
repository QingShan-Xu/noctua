// Command auxiliary exposes Core operations that have no REST endpoint.
// It has no listener. The app supplies each request over a private pipe.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/heartleo/zlib/core/format"
	"github.com/heartleo/zlib/core/library"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/service"
	replica "github.com/heartleo/zlib/core/sync"
)

type request struct {
	Action, Directory, Name, Author, Language, Text                      string
	Cover                                                                []byte
	Collection, Book, Backend, Endpoint, Region, Bucket, Account, Secret string
}

func main() {
	var in request
	if json.NewDecoder(os.Stdin).Decode(&in) != nil || run(in) != nil {
		os.Exit(1)
	}
}

func run(in request) error {
	if in.Action == "edition" {
		return edition(in)
	}
	if !filepath.IsAbs(in.Directory) {
		return os.ErrInvalid
	}
	if in.Action == "sync" {
		return syncLibrary(in)
	}
	s, err := library.Open(in.Directory)
	if err != nil {
		return err
	}
	defer s.Close()
	switch in.Action {
	case "create":
		if strings.TrimSpace(in.Name) == "" {
			return os.ErrInvalid
		}
		c := model.Collection{Name: in.Name}
		if err = s.SaveCollection(&c); err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(c)
	case "list":
		list, err := s.ListCollections()
		if err != nil {
			return err
		}
		if list == nil {
			list = []model.Collection{}
		}
		return json.NewEncoder(os.Stdout).Encode(list)
	case "add":
		return s.AddToCollection(in.Book, in.Collection)
	case "remove":
		return s.RemoveFromCollection(in.Book, in.Collection)
	}
	return os.ErrInvalid
}

func edition(in request) error {
	ir := model.BookIR{Title: in.Name, Authors: []string{in.Author}, Language: in.Language, CoverMediaType: "image/png", CoverData: in.Cover}
	for line := range strings.SplitSeq(in.Text, "\n") {
		if title, ok := strings.CutPrefix(line, "# "); ok {
			ir.Chapters = append(ir.Chapters, model.IRChapter{Title: title})
		} else if line != "" {
			if len(ir.Chapters) == 0 {
				return os.ErrInvalid
			}
			c := &ir.Chapters[len(ir.Chapters)-1]
			c.Blocks = append(c.Blocks, model.IRBlock{Kind: model.IRBlockParagraph, Text: line})
		}
	}
	work, err := os.MkdirTemp("", "edition-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	file := filepath.Join(work, "book.epub")
	if err = format.WriteEPUB(&ir, file); err != nil {
		return err
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(os.Stdout, f)
	return err
}

func syncLibrary(in request) error {
	cfg := service.Config{DataDir: in.Directory}
	if in.Backend == "Obsidian" {
		if !filepath.IsAbs(in.Endpoint) {
			return os.ErrInvalid
		}
		cfg.ObsidianDir = in.Endpoint
	} else {
		u, err := url.Parse(in.Endpoint)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return os.ErrInvalid
		}
		var b replica.Backend
		switch in.Backend {
		case "WebDAV":
			b = replica.WebDAVBackend{BaseURL: in.Endpoint, Username: in.Account, Password: in.Secret}
		case "S3":
			b = replica.S3Backend{Endpoint: in.Endpoint, Bucket: in.Bucket, Region: in.Region, AccessKey: in.Account, SecretKey: in.Secret}
		default:
			return os.ErrInvalid
		}
		cfg.SyncBackends = []replica.Backend{b}
	}
	a, err := service.Open(cfg)
	if err != nil {
		return err
	}
	defer a.Close()
	if cfg.ObsidianDir != "" {
		books, err := a.Store.ListBooks(library.BookFilter{})
		if err != nil {
			return err
		}
		var result error
		for _, book := range books {
			_, err = a.SyncVault(book.ID)
			result = errors.Join(result, err)
		}
		return result
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	return a.Sync(ctx)
}
