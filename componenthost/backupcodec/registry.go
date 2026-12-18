package backupcodec

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	shared "github.com/AviaryDevs/solovey-host/componenthost/backupcodec"
	"github.com/gin-gonic/gin"
)

type ExportContext struct {
	Gin     *gin.Context
	Exclude string
	Plain   []byte
}

type ExportResult struct {
	Payload       []byte
	Encrypted     bool
	AuditEvent    string
	AuditSeverity string
	AuditDetails  map[string]any
	PlainBytes    int64
	PayloadBytes  int64
}

type ExportStreamContext struct {
	Gin         *gin.Context
	Exclude     string
	Plain       io.ReadSeeker
	Destination io.Writer
}

type ExportCodec struct {
	Selected     func(*gin.Context) bool
	Preflight    func(*gin.Context) error
	Encode       func(ExportContext) (ExportResult, error)
	EncodeStream func(ExportStreamContext) (ExportResult, error)
}

type ImportContext struct {
	Gin     *gin.Context
	Payload []byte
}

type ImportStreamContext struct {
	Gin         *gin.Context
	Source      io.ReadSeeker
	Destination io.WriteSeeker
	MaxBytes    int64
}

type ImportCodec struct {
	HeaderBytes       int
	PassphraseFields  []string
	Match             func([]byte) bool
	Decode            func(ImportContext) ([]byte, error)
	DecodeStream      func(ImportStreamContext) error
	FailureAuditEvent string
}

type Error struct {
	Status int
	Class  string
	Err    error
}

func NewError(status int, class string, err error) error {
	if status == 0 {
		status = http.StatusInternalServerError
	}
	if class == "" {
		class = "failed"
	}
	return &Error{Status: status, Class: class, Err: err}
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Class, e.Err)
	}
	return e.Class
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

var codecs shared.Registry[*gin.Context, ExportCodec, ImportCodec]

func RegisterExport(name string, codec ExportCodec) (func(), error) {
	if codec.Encode == nil && codec.EncodeStream == nil {
		return nil, fmt.Errorf("backup export codec %q is incomplete", name)
	}
	return codecs.RegisterExport(name, codec.Selected, codec)
}

func RegisterImport(name string, codec ImportCodec) (func(), error) {
	if codec.Decode == nil && codec.DecodeStream == nil {
		return nil, fmt.Errorf("backup import codec %q is incomplete", name)
	}
	return codecs.RegisterImport(name, shared.ImportCodec[ImportCodec]{HeaderBytes: codec.HeaderBytes,
		PassphraseFields: codec.PassphraseFields, Match: codec.Match, Codec: codec})
}

func selectionError(err error) error {
	switch err {
	case nil:
		return nil
	case shared.ErrAmbiguous:
		return NewError(http.StatusBadRequest, "backup_codec_ambiguous", nil)
	default:
		return NewError(http.StatusInternalServerError, "backup_codec_failed", nil)
	}
}

func SelectedExport(c *gin.Context) (string, ExportCodec, bool, error) {
	name, codec, ok, err := codecs.SelectedExport(c)
	return name, codec, ok, selectionError(err)
}

func MaxImportHeaderBytes() int        { return codecs.MaxImportHeaderBytes() }
func ImportPassphraseFields() []string { return codecs.ImportPassphraseFields() }
func MatchingImport(header []byte) (string, ImportCodec, bool, error) {
	name, selected, ok, err := codecs.MatchingImport(header)
	codec := selected.Codec
	codec.PassphraseFields = selected.PassphraseFields
	return name, codec, ok, selectionError(err)
}

func ExportRequested(c *gin.Context) bool {
	if c == nil || c.Request == nil || c.Request.URL == nil {
		return false
	}
	for key, values := range c.Request.URL.Query() {
		normalized := strings.ToLower(strings.TrimSpace(key))
		if (normalized == "backupcodec" || normalized == "backupencryption" ||
			(strings.HasPrefix(normalized, "encrypt") && strings.HasSuffix(normalized, "backup"))) &&
			hasRequestedValue(values) {
			return true
		}
	}
	return false
}

func HTTPError(err error, fallbackClass string) (int, string) {
	var codecErr *Error
	if errors.As(err, &codecErr) {
		status, class := codecErr.Status, codecErr.Class
		if status < 400 || status > 599 {
			status = http.StatusInternalServerError
		}
		if !validErrorClass(class) {
			class = "failed"
		}
		return status, class
	}
	if fallbackClass == "" {
		fallbackClass = "failed"
	}
	return http.StatusInternalServerError, fallbackClass
}

func hasRequestedValue(values []string) bool {
	if len(values) == 0 {
		return true
	}
	for _, value := range values {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "", "0", "false", "no", "off", "none", "plain":
		default:
			return true
		}
	}
	return false
}

func validErrorClass(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for _, character := range value {
		if character >= 'a' && character <= 'z' || character >= '0' && character <= '9' || character == '_' {
			continue
		}
		return false
	}
	return true
}
