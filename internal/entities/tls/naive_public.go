package entitytls

import (
	"crypto/x509"

	"github.com/AviaryDevs/solovey-backend/storage/model"
)

// PublicLeafReader defers reading the selected TLS row's public certificate
// until a client format needs it. Panel owns the row and its configured path.
func PublicLeafReader(server *model.Tls) func() *x509.Certificate {
	if server == nil {
		return nil
	}
	return func() *x509.Certificate {
		return parseLeafCert(certPEMFromTLS(decodeTLSMap(server.Server)))
	}
}
