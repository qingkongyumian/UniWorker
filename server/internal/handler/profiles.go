package handler

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

func (s *Server) profileText(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	body, err := s.Store.Profile(r.Context(), q.Get("kind"), q.Get("name"))
	if err != nil {
		writeErr(w, 404, "版本不存在")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]string{"body": body})
}

// Preview the single markdown file in memory. Never extract paths or execute package code.
func (s *Server) profilePreview(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(io.LimitReader(r.Body, 1048577))
	if err != nil || len(b) > 1048576 {
		writeErr(w, 400, "文件上限 1 MiB")
		return
	}
	if r.URL.Query().Get("zip") == "1" {
		z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil || len(z.File) > 500 {
			writeErr(w, 400, "无效压缩包或条目超过 500")
			return
		}
		var match *zip.File
		for _, f := range z.File {
			if !f.Mode().IsRegular() || path.Base(f.Name) != "SKILL.md" {
				continue
			}
			if match != nil {
				writeErr(w, 400, "一次只能导入一个 SKILL.md")
				return
			}
			match = f
		}
		if match == nil || match.UncompressedSize64 > 16000 {
			writeErr(w, 400, "缺少 SKILL.md 或正文过长")
			return
		}
		reader, err := match.Open()
		if err != nil {
			writeErr(w, 400, "无法读取正文")
			return
		}
		defer reader.Close()
		b, err = io.ReadAll(io.LimitReader(reader, 16001))
		if err != nil {
			writeErr(w, 400, "压缩包校验失败")
			return
		}
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 || utf8.RuneCount(b) > 4000 || strings.TrimSpace(string(b)) == "" {
		writeErr(w, 400, "仅支持 1–4000 字 UTF-8 文本")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]string{"body": s.Engine.Redactor.RedactString(string(b))})
}

func (s *Server) addModel(w http.ResponseWriter, r *http.Request) {
	var b struct{ Name string }
	if json.NewDecoder(r.Body).Decode(&b) != nil || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:/-]{0,127}$`).MatchString(b.Name) {
		writeErr(w, 400, "模型名称无效")
		return
	}
	if err := s.Store.AddProfile(r.Context(), "model", b.Name, ""); err != nil {
		writeErr(w, 409, "模型登记失败或已存在")
		return
	}
	p := s.currentPrincipal(r)
	s.Store.AppendAudit(r.Context(), p.UserID, p.DisplayName, "model.add", "model", b.Name, "")
	writeJSON(w, 201, map[string]string{"name": b.Name})
}
