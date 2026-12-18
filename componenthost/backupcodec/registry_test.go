package backupcodec

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestExportRequestDetectionIsBoundedToKnownSelectors(t *testing.T) {
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest("GET", "/backup?backupEncryption=owner", nil)
	if !ExportRequested(context) {
		t.Fatal("explicit codec selection was not detected")
	}
	context.Request = httptest.NewRequest("GET", "/backup?backupEncryption=none", nil)
	if ExportRequested(context) {
		t.Fatal("plain selection was treated as codec request")
	}
}
