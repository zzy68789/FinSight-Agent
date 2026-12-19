// Package document 在受限的子进程中调用内嵌的 WebAssembly PDFium。
// 进程退出后释放编译和解析内存，父进程不加载模型或第三方本地动态库。
package document

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	pdfium "github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

const MaxFile = 20 << 20

var ErrPDF = errors.New("无法读取 PDF，请选择有文字层、未加密的完整文件")
var ErrBusy = errors.New("正在解析其他文件，请稍后重试")

// Reader 限制全局解析并发，cache 只存 PDFium 的编译结果，不存上传件。
type Reader struct {
	cache string        // 同平台模块编译缓存
	limit chan struct{} // 解析进程并发限制
}

// New 同一服务实例同时只运行一个解析进程。
func New(cache string) *Reader { return &Reader{cache: cache, limit: make(chan struct{}, 1)} }

// Pages 仅把字节送入同一二进制的隔离入口，不传服务密钥、客户端文件名或路径。
func (r *Reader) Pages(ctx context.Context, b []byte, n int) ([]string, error) {
	if len(b) > MaxFile || !bytes.HasPrefix(b, []byte("%PDF-")) {
		return nil, ErrPDF
	}
	select {
	case r.limit <- struct{}{}:
		defer func() { <-r.limit }()
	default:
		return nil, ErrBusy
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	path, err := os.Executable()
	if err != nil {
		return nil, ErrPDF
	}
	cmd := exec.CommandContext(ctx, path, "pdf-worker", strconv.Itoa(n), r.cache)
	cmd.Env = []string{"GOMAXPROCS=2", "GOMEMLIMIT=256MiB"}
	cmd.Stdin = bytes.NewReader(b)
	buf, err := cmd.Output()
	if err != nil {
		return nil, ErrPDF
	}
	var pages []string
	if json.Unmarshal(buf, &pages) != nil || len(pages) == 0 || len(pages) > n {
		return nil, ErrPDF
	}
	return pages, nil
}

// Worker 只读标准输入。文件系统不映射到 WASM，线性内存上限为 192 MiB。
func Worker(in io.Reader, out io.Writer, limit int, dir string) error {
	if limit < 1 || limit > 120 {
		return ErrPDF
	}
	raw, err := io.ReadAll(io.LimitReader(in, MaxFile+1))
	if err != nil || len(raw) > MaxFile || !bytes.HasPrefix(raw, []byte("%PDF-")) {
		return ErrPDF
	}
	return withPDF(dir, func(pdf pdfium.Pdfium) error { return readPages(pdf, out, raw, limit) })
}

// Prepare 在构建镜像时编译随二进制发布的 PDFium，不读取任何用户文档。
func Prepare(dir string) error {
	if dir == "" {
		return errors.New("预编译需要缓存目录")
	}
	return withPDF(dir, func(pdfium.Pdfium) error { return nil })
}

// 构建时和运行时共用相同 WASM 配置。目录必须受保护，不接收客户端指定的路径。
func withPDF(dir string, fn func(pdfium.Pdfium) error) error {
	config := wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling).WithMemoryLimitPages(3072)
	if dir != "" {
		cache, err := wazero.NewCompilationCacheWithDir(dir)
		if err != nil {
			return err
		}
		defer cache.Close(context.Background())
		config = config.WithCompilationCache(cache)
	}
	pool, err := webassembly.Init(webassembly.Config{MaxTotal: 1, RuntimeConfig: config, FSConfig: wazero.NewFSConfig(), Stdout: io.Discard, Stderr: io.Discard})
	if err != nil {
		return err
	}
	defer pool.Close()
	pdf, err := pool.GetInstance(5 * time.Second)
	if err != nil {
		return err
	}
	defer pdf.Close()
	return fn(pdf)
}

// readPages 在隔离的模块内按页提取文本，并限制总输出。
func readPages(pdf pdfium.Pdfium, out io.Writer, raw []byte, limit int) error {
	doc, err := pdf.OpenDocument(&requests.OpenDocument{File: &raw})
	if err != nil {
		return ErrPDF
	}
	defer pdf.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	count, err := pdf.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil || count.PageCount <= 0 || count.PageCount > 2000 {
		return ErrPDF
	}
	pages := make([]string, 0, min(limit, count.PageCount))
	size := 0
	norm := strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u00a0", " ", "\u3000", " ", "\x00", "")
	for i := 0; i < min(limit, count.PageCount); i++ {
		page, err := pdf.GetPageText(&requests.GetPageText{Page: requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: i}}})
		if err != nil || !utf8.ValidString(page.Text) || utf8.RuneCountInString(page.Text) > 40000 {
			return ErrPDF
		}
		size += len(page.Text)
		if size > 4<<20 {
			return ErrPDF
		}
		pages = append(pages, norm.Replace(page.Text))
	}
	return json.NewEncoder(out).Encode(pages)
}
