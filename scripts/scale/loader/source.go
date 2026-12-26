package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"folio/internal/postpack"
)

const batchSize = 250

type stats struct {
	Posts         int            `json:"posts"`
	Answers       int            `json:"answers"`
	TextBytes     int64          `json:"text_bytes"`
	StoredBytes   int64          `json:"stored_bytes"`
	DuplicateID   int            `json:"duplicate_id"`
	DuplicateText int            `json:"duplicate_text"`
	Batches       int            `json:"batches"`
	BySite        map[string]int `json:"by_site"`
}

type sourceID struct {
	author uint64
	id     int64
}

type selection struct {
	authors  map[string]uint64
	seenID   map[sourceID]struct{}
	seenText map[[32]byte]struct{}
	target   int64
	limit    int
	Stats    stats
	pending  []article
	size     int
}

type batch struct {
	Number             int
	Rows               []article
	Data               []byte
	Object             string
	Fingerprint        [32]byte
	TextBytes, Answers int
}

func newSelection(authors map[string]uint64, target int64, limit int) *selection {
	return &selection{
		authors: authors, target: target, limit: limit, Stats: stats{BySite: map[string]int{}},
		seenID: map[sourceID]struct{}{}, seenText: map[[32]byte]struct{}{},
	}
}

func (s *selection) done() bool {
	return s.Stats.TextBytes >= s.target || (s.limit > 0 && s.Stats.Posts >= s.limit)
}

func (s *selection) add(line []byte) (bool, error) {
	var r thread
	if err := json.Unmarshal(line, &r); err != nil {
		return false, err
	}
	row, err := materialize(r, s.authors[r.Site])
	if err != nil {
		return false, err
	}
	sid := sourceID{row.Post.AuthorID, row.SourceID}
	if _, ok := s.seenID[sid]; ok {
		s.Stats.DuplicateID++
		return false, nil
	}
	s.seenID[sid] = struct{}{}
	if _, ok := s.seenText[row.Digest]; ok {
		s.Stats.DuplicateText++
		return false, nil
	}
	s.seenText[row.Digest] = struct{}{}
	s.Stats.Posts++
	s.Stats.Answers += row.Answers
	s.Stats.TextBytes += int64(row.Bytes)
	s.Stats.StoredBytes += int64(len(row.Body))
	s.Stats.BySite[row.Site]++
	s.pending = append(s.pending, row)
	s.size += len(row.Body)
	return true, nil
}

func (s *selection) batch() (*batch, error) {
	s.Stats.Batches++
	b := &batch{Number: s.Stats.Batches, Rows: s.pending}
	var raw bytes.Buffer
	raw.Grow(s.size)
	for _, row := range b.Rows {
		raw.WriteString(row.Body)
		b.TextBytes += row.Bytes
		b.Answers += row.Answers
	}
	b.Data = raw.Bytes()
	sum := sha256.Sum256(b.Data)
	b.Object = postpack.Object(sum)
	fp := sha256.New()
	enc := json.NewEncoder(fp)
	pos := 0
	for i := range b.Rows {
		r := &b.Rows[i]
		next := pos + len(r.Body)
		key, err := postpack.Key(sum, int64(pos), r.Post.ID, b.Data[pos:next])
		if err != nil {
			return nil, err
		}
		r.Post.ContentKey = key
		// 指纹包括署名、排序、数据库元信息和纯文字口径。拒绝用变动后的输入续传。
		if err := enc.Encode(r.Post); err != nil {
			return nil, err
		}
		fp.Write(r.Digest[:])
		pos = next
	}
	copy(b.Fingerprint[:], fp.Sum(nil))
	s.pending = nil
	s.size = 0
	return b, nil
}

type input struct {
	file            *os.File
	scan            *bufio.Scanner
	name, site      string
	count, expected int
}

func openSource(dir string, num int) (*input, error) {
	base := filepath.Join(dir, fmt.Sprintf("%03d", num))
	data, err := os.ReadFile(base + ".meta.json")
	if err != nil {
		return nil, err
	}
	var meta struct {
		Source struct{ Path string }
		Size   int64
		Posts  int
		SHA256 string
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	f, err := os.Open(base + ".jsonl")
	if err != nil {
		return nil, err
	}
	digest := sha256.New()
	n, err := io.Copy(digest, f)
	site, _, _ := strings.Cut(meta.Source.Path, "/")
	if err != nil || n != meta.Size || meta.Posts < 1 || fmt.Sprintf("%x", digest.Sum(nil)) != meta.SHA256 || sites[site] == "" {
		_ = f.Close()
		return nil, fmt.Errorf("第 %d 片清洗结果不完整或来源不明", num)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		_ = f.Close()
		return nil, err
	}
	scan := bufio.NewScanner(f)
	scan.Buffer(make([]byte, 128<<10), 4<<20)
	return &input{file: f, scan: scan, name: base, site: site, expected: meta.Posts}, nil
}

// 首四片轮流选取，保证一万帖与全量都能覆盖编程、系统、数据库和运维。
// 后续按清单顺序增量读取，旧批号和已校验的范围不随新增分片变化。
func (s *selection) stream(dir string, end int, send func(*batch) error) error {
	var files []*input
	defer func() {
		for _, f := range files {
			_ = f.file.Close()
		}
	}()
	flush := func() error {
		if len(s.pending) == 0 {
			return nil
		}
		b, err := s.batch()
		if err != nil {
			return err
		}
		return send(b)
	}
	for i := 1; i <= end; {
		count := 1
		if i == 1 {
			count = 4
		}
		for range count {
			f, err := openSource(dir, i)
			if err != nil {
				return err
			}
			files = append(files, f)
			i++
		}
		for len(files) > 0 {
			active := files[:0]
			for _, f := range files {
				if !f.scan.Scan() {
					if err := f.scan.Err(); err != nil {
						return err
					}
					if f.count != f.expected {
						return fmt.Errorf("分片 %s 条数不符", f.name)
					}
					_ = f.file.Close()
					continue
				}
				f.count++
				ok, err := s.add(f.scan.Bytes())
				if err != nil {
					return fmt.Errorf("分片 %s 第 %d 行: %w", f.name, f.count, err)
				}
				if ok && s.pending[len(s.pending)-1].Site != f.site {
					return fmt.Errorf("来源与清单不一致")
				}
				if len(s.pending) >= batchSize || s.size > postpack.MaxPackSize-postpack.MaxBodySize || s.done() {
					if err := flush(); err != nil {
						return err
					}
				}
				if s.done() {
					return nil
				}
				active = append(active, f)
			}
			files = active
		}
	}
	// 中间阶段保留边界完整，下次重读不足一批的尾部。
	return nil
}
