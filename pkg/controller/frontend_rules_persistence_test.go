package controller

import (
	"os"
	"testing"

	"github.com/haproxytech/client-native/v6/models"
	"github.com/haproxytech/kubernetes-ingress/pkg/handler"
	"github.com/haproxytech/kubernetes-ingress/pkg/utils"
	"github.com/stretchr/testify/require"
)

// Exercise the actual registered handlers and the first committed file. Checking
// only the in-memory rule list misses the startup bug which dropped map lookups.
func TestFrontendTLSFirstCommitContainsFreshMapRules(t *testing.T) {
	c := buildGlobalTestController(t)
	require.NoError(t, c.haproxy.UploadFrontends())
	c.initHandlers()
	chain := c.updateHandlers[len(c.updateHandlers)-3:]
	require.IsType(t, handler.Refresh{}, chain[0])
	require.IsType(t, &handler.Frontend{}, chain[1])
	require.IsType(t, handler.TLS{}, chain[2])
	require.NoError(t, c.setupHAProxyRules())
	c.store.ConfigMaps.Main.Annotations = map[string]string{"clean-certs": "false"}
	require.NoError(t, c.haproxy.APIStartTransaction())
	require.NoError(t, c.haproxy.FrontendBindCreate("https", models.Bind{Name: "secure", Address: "127.0.0.1", Port: utils.PtrInt64(8443), BindParams: models.BindParams{Ssl: true, SslCertificate: "/test/certificates", Alpn: "h2,http/1.1"}}))
	for _, step := range chain {
		require.NoError(t, step.Update(c.store, c.haproxy, c.annotations))
	}
	require.NoError(t, c.haproxy.APICommitTransaction())
	c.haproxy.APIDisposeTransaction()
	config, err := os.ReadFile(c.haproxy.MainCFGFile)
	require.NoError(t, err)
	require.Contains(t, string(config), "set-var(txn.host_match)")
	require.Contains(t, string(config), "host.map")
	require.Contains(t, string(config), "path-prefix.map")
	require.Contains(t, string(config), "crt /test/certificates")
	require.Contains(t, string(config), "alpn h2,http/1.1")
}
