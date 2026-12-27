package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/beancount-gs/api/internal/http/gen"
	"github.com/beancount-gs/api/internal/ledger"
	"github.com/gin-gonic/gin"
)

const maxReceipt = 8 << 20

func readReceipt(c *gin.Context) (ledger.ReceiptFile, string, error) {
	var f ledger.ReceiptFile
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxReceipt+(64<<10))
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		return f, "", errors.New("请选择不超过 8 MB 的文件")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxReceipt+1))
	if err != nil || len(data) == 0 || len(data) > maxReceipt {
		return f, "", errors.New("文件为空或超过 8 MB")
	}
	mime := strings.Split(http.DetectContentType(data), ";")[0]
	ext := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "application/pdf": ".pdf", "text/plain": ".txt"}[mime]
	if ext == "" {
		return f, "", errors.New("仅支持 PNG、JPEG、PDF 或 UTF-8 文本账单")
	}
	return ledger.ReceiptFile{Data: data, Extension: ext}, mime, nil
}

type limitedText struct{ Buffer bytes.Buffer }

func (b *limitedText) Write(p []byte) (int, error) {
	if b.Buffer.Len()+len(p) > 64000 {
		return 0, errors.New("账单过长")
	}
	return b.Buffer.Write(p)
}
func receiptText(ctx context.Context, f ledger.ReceiptFile) (string, error) {
	if f.Extension == ".pdf" {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		var buf limitedText
		cmd := exec.CommandContext(ctx, "pdftotext", "-enc", "UTF-8", "-", "-")
		cmd.Stdin = bytes.NewReader(f.Data)
		cmd.Stdout = &buf
		if cmd.Run() != nil || strings.TrimSpace(buf.Buffer.String()) == "" {
			return "", errors.New("无法提取 PDF 文字，请上传单笔账单截图或检查 pdftotext")
		}
		return buf.Buffer.String(), nil
	}
	if f.Extension == ".txt" {
		if len(f.Data) > 64000 || !utf8.Valid(f.Data) {
			return "", errors.New("请上传 64 KB 以内的 UTF-8 文本")
		}
		return string(f.Data), nil
	}
	return "", nil
}
func (h *TransactionHandlers) RecognizeReceipt(c *gin.Context) {
	l, ok := requireLedger(c, h.Store, "editor")
	if !ok {
		return
	}
	f, mime, err := readReceipt(c)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	ctx := c.Request.Context()
	var r ledger.Receipt
	if corrected := c.PostForm("receipt"); corrected != "" {
		if json.Unmarshal([]byte(corrected), &r) != nil {
			BadRequest(c, "无效账单")
			return
		}
	} else {
		text, err := receiptText(ctx, f)
		if err != nil {
			BadRequest(c, err.Error())
			return
		}
		r, err = h.Service.RecognizeReceipt(ctx, *l, f, text, mime)
		if err != nil {
			BadRequest(c, err.Error())
			return
		}
	}
	matches, err := h.Service.ReceiptMatches(ctx, *l, r)
	if err != nil {
		h.writeCreateError(c, *l, err)
		return
	}
	list := make([]gen.Transaction, 0, len(matches))
	for _, t := range matches {
		list = append(list, toGenTransaction(t))
	}
	c.JSON(200, gin.H{"receipt": r, "matches": list, "revision": l.Revision})
}
func (h *TransactionHandlers) SaveReceipt(c *gin.Context) {
	l, rev, ok := requireLedgerWrite(c, h.Store)
	if !ok {
		return
	}
	f, _, err := readReceipt(c)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	var r ledger.Receipt
	if json.Unmarshal([]byte(c.PostForm("receipt")), &r) != nil {
		BadRequest(c, "无效账单")
		return
	}
	u := CurrentUser(c)
	err = h.Service.SaveReceipt(c.Request.Context(), *l, r, f, c.PostForm("target"), rev, ledger.Actor{UserID: u.ID, Login: u.Login})
	if errors.Is(err, ledger.ErrReceiptExists) || errors.Is(err, ledger.ErrReceiptMatch) {
		Error(c, 409, "RECEIPT_DUPLICATE", err.Error(), nil)
		return
	}
	if err != nil {
		h.writeCreateError(c, *l, err)
		return
	}
	c.Status(204)
}

var receiptID = regexp.MustCompile(`^receipt-[a-f0-9]{64}$`)

var receiptInlineTypes = map[string]string{
	".jpg": "image/jpeg",
	".png": "image/png",
	".pdf": "application/pdf",
	".txt": "text/plain; charset=utf-8",
}

func (h *TransactionHandlers) DownloadReceipt(c *gin.Context) {
	l, ok := requireLedger(c, h.Store, "")
	if !ok {
		return
	}
	id := c.Param("receipt_id")
	inline := c.Query("inline") == "1" || c.Query("inline") == "true"
	if receiptID.MatchString(id) {
		root, err := os.OpenRoot(l.DataPath)
		if err == nil {
			defer root.Close()
			for _, ext := range []string{".jpg", ".png", ".pdf", ".txt"} {
				file, err := root.Open("documents/" + id + ext)
				if err != nil {
					continue
				}
				defer file.Close()
				c.Header("X-Content-Type-Options", "nosniff")
				c.Header("Cache-Control", "private, no-store")
				if inline {
					c.Header("Content-Disposition", "inline; filename="+id+ext)
					c.Header("Content-Type", receiptInlineTypes[ext])
				} else {
					c.Header("Content-Disposition", "attachment; filename="+id+ext)
					c.Header("Content-Type", "application/octet-stream")
				}
				http.ServeContent(c.Writer, c.Request, id+ext, time.Time{}, file)
				return
			}
		}
	}
	c.Status(404)
}
